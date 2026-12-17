#include "llama.h"

#include <cstdio>
#include <cstring>
#include <mutex>
#include <string>
#include <vector>

struct proof_engine {
    llama_model * model = nullptr;
    llama_context * ctx = nullptr;
    const llama_vocab * vocab = nullptr;
    int n_threads = 4;
    std::mutex mu;
};

static std::once_flag backend_once;

static void quiet_log(ggml_log_level, const char *, void *) {}

static void set_err(char * err, int errlen, const char * msg) {
    if (err && errlen > 0) {
        std::snprintf(err, (size_t) errlen, "%s", msg ? msg : "unknown error");
    }
}

extern "C" {

proof_engine * proof_load(const char * path, int n_threads, const char * backend_dir, char * err, int errlen) {
    std::call_once(backend_once, [] {
        llama_log_set(quiet_log, nullptr);
        llama_backend_init();
    });

    if (backend_dir && backend_dir[0]) {
        ggml_backend_load_all_from_path(backend_dir);
    }
    ggml_backend_load_all();

    auto * e = new proof_engine();
    e->n_threads = n_threads > 0 ? n_threads : 4;

    llama_model_params mp = llama_model_default_params();
    mp.n_gpu_layers = 0;
    e->model = llama_model_load_from_file(path, mp);
    if (!e->model) {
        set_err(err, errlen, "cannot load GGUF model");
        delete e;
        return nullptr;
    }
    e->vocab = llama_model_get_vocab(e->model);
    if (!e->vocab) {
        set_err(err, errlen, "model has no vocabulary");
        llama_model_free(e->model);
        delete e;
        return nullptr;
    }

    llama_context_params cp = llama_context_default_params();
    cp.n_ctx = 4096;
    cp.n_batch = 512;
    cp.n_ubatch = 512;
    cp.n_threads = e->n_threads;
    cp.n_threads_batch = e->n_threads;
    cp.no_perf = true;
    e->ctx = llama_init_from_model(e->model, cp);
    if (!e->ctx) {
        set_err(err, errlen, "cannot create llama context");
        llama_model_free(e->model);
        delete e;
        return nullptr;
    }
    return e;
}

void proof_free(proof_engine * e) {
    if (!e) return;
    if (e->ctx) llama_free(e->ctx);
    if (e->model) llama_model_free(e->model);
    delete e;
}

static int decode_tokens(proof_engine * e, const llama_token * toks, int n, int pos0, bool want_logits) {
    llama_batch batch = llama_batch_init(n > 0 ? n : 1, 0, 1);
    for (int i = 0; i < n; i++) {
        batch.token[i] = toks[i];
        batch.pos[i] = pos0 + i;
        batch.n_seq_id[i] = 1;
        batch.seq_id[i][0] = 0;
        batch.logits[i] = (want_logits && i == n - 1) ? 1 : 0;
    }
    batch.n_tokens = n;
    int rc = llama_decode(e->ctx, batch);
    llama_batch_free(batch);
    return rc;
}

int proof_generate(
    proof_engine * e,
    const char * system,
    const char * user,
    int max_tokens,
    char * out, int outlen,
    char * err, int errlen)
{
    if (!e || !e->ctx) {
        set_err(err, errlen, "engine is not loaded");
        return -1;
    }
    std::lock_guard<std::mutex> lock(e->mu);
    if (outlen > 0) out[0] = 0;

    // Reuse one context, but start each request with a clean memory.
    llama_memory_clear(llama_get_memory(e->ctx), true);

    const char * tmpl = llama_model_chat_template(e->model, nullptr);
    llama_chat_message msgs[2] = {
        {"system", system ? system : ""},
        {"user", user ? user : ""},
    };

    std::string prompt;
    if (tmpl) {
        int need = llama_chat_apply_template(tmpl, msgs, 2, true, nullptr, 0);
        if (need > 0) {
            prompt.resize((size_t) need + 1);
            int got = llama_chat_apply_template(tmpl, msgs, 2, true, prompt.data(), (int) prompt.size());
            if (got < 0) {
                prompt.clear();
            } else {
                prompt.resize((size_t) got);
            }
        }
    }
    if (prompt.empty()) {
        prompt = "<|startoftext|><|im_start|>system\n";
        prompt += system ? system : "";
        prompt += "<|im_end|>\n<|im_start|>user\n";
        prompt += user ? user : "";
        prompt += "<|im_end|>\n<|im_start|>assistant\n";
    }

    int n_max = (int) prompt.size() + 16;
    std::vector<llama_token> tokens((size_t) n_max);
    int n = llama_tokenize(e->vocab, prompt.c_str(), (int32_t) prompt.size(), tokens.data(), n_max, true, true);
    if (n < 0) {
        n_max = -n + 8;
        tokens.resize((size_t) n_max);
        n = llama_tokenize(e->vocab, prompt.c_str(), (int32_t) prompt.size(), tokens.data(), n_max, true, true);
    }
    if (n <= 0) {
        set_err(err, errlen, "cannot tokenize the prompt");
        return -1;
    }
    tokens.resize((size_t) n);

    // Context: prompt + output must fit.
    if (n + max_tokens + 16 >= 4096) {
        set_err(err, errlen, "prompt is too long");
        return -1;
    }

    const int chunk = 512;
    for (int off = 0; off < n; off += chunk) {
        int take = n - off < chunk ? n - off : chunk;
        bool last = off + take >= n;
        int rc = decode_tokens(e, tokens.data() + off, take, off, last);
        if (rc != 0) {
            set_err(err, errlen, "llama_decode failed on the prompt");
            return -1;
        }
    }

    llama_sampler * smpl = llama_sampler_chain_init(llama_sampler_chain_default_params());
    if (!smpl) {
        set_err(err, errlen, "cannot create sampler");
        return -1;
    }
    // Low-temperature sampling follows the model card and is more stable
    // than greedy for this small model.
    llama_sampler_chain_add(smpl, llama_sampler_init_top_k(50));
    llama_sampler_chain_add(smpl, llama_sampler_init_top_p(0.1f, 1));
    llama_sampler_chain_add(smpl, llama_sampler_init_temp(0.1f));
    llama_sampler_chain_add(smpl, llama_sampler_init_dist(0));

    std::string result;
    int n_past = n;
    for (int i = 0; i < max_tokens; i++) {
        llama_token id = llama_sampler_sample(smpl, e->ctx, -1);
        if (id < 0 || llama_vocab_is_eog(e->vocab, id)) break;

        char piece[512];
        int np = llama_token_to_piece(e->vocab, id, piece, (int) sizeof(piece), 0, true);
        if (np <= 0) break;
        std::string s(piece, (size_t) np);
        if (s.find('\n') != std::string::npos) {
            s = s.substr(0, s.find('\n'));
            result += s;
            break;
        }
        result += s;
        if ((int) result.size() >= outlen - 1) break;

        int rc = decode_tokens(e, &id, 1, n_past, true);
        if (rc != 0) break;
        n_past++;
    }
    llama_sampler_free(smpl);

    if ((int) result.size() >= outlen) result.resize((size_t) outlen - 1);
    std::memcpy(out, result.data(), result.size());
    out[result.size()] = 0;
    return 0;
}

} // extern "C"
