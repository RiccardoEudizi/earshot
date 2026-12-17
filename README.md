# Earshot

Transcribes the audio this computer plays — calls, videos, voice notes — with
speaker labels, entirely on the machine. The interface is MyGo's native UI:
one Geist Mono typeface, drawn by the GPU.

- **Speech:** Cohere Transcribe 2 Nano (0.45B), 14 languages, Q8_0 GGUF on
  the CrispASR engine
- **Diarization:** pyannote segmentation 3.0 + 3D-Speaker CAM++ embeddings,
  refined offline when a recording stops
- **Speech detection:** Silero VAD
- **Capture:** WASAPI loopback and microphone on Windows, PulseAudio/PipeWire
  monitor and microphone on Linux
- **Storage:** one folder per session with WAV audio and a JSON transcript
- **Optional proofreading:** LFM2.5-350M Q4 through llama.cpp, in-process with
  cgo, to review grammar and obvious recognition errors

## Run it

The first run downloads about 515 MB of speech models into the app's user
data folder and loads them. After that everything is offline. Proofreading is
opt-in and adds a separate 219 MB GGUF download.

```sh
go run .
```

Set `EARSHOT_MODELS` to use a model folder elsewhere. The app uses
`mygo.App.Path(mygo.PathUserData)/models` by default.

## Proofreading (optional)

Settings → Proofreading turns on LFM2.5-350M Q4_K_M. The model is loaded
in-process through llama.cpp (cgo), not through a server or Python. It runs
after the speaker pass, one row at a time, and the transcript stays usable
while it works.

- **Language:** the session language selector (header) tells the model which
  language to keep. “Auto” keeps each line's own language.
- **Guardrails:** a correction is rejected if it adds, removes, moves, or
  replaces a word with a different one, changes numbers, times, or
  first/second/third-person pronouns, or changes too many words. Corrections
  are in-place; lines that need rewording keep their original text.
- **Spellcheck fallback:** compact Italian and English word lists catch
  clear one-letter slips such as `capoteno` → `capotreno` even when the
  model leaves the line unchanged. It only touches lowercase words with a
  single, unambiguous correction.
- **Review:** the ✎ marker and the sparkle button open a word-level diff with
  per-row revert and “revert all”.
- **No WER:** without a reference transcript the app reports word edits, not
  WER. The review says so.
- **Cost:** ~0.7 s per row with 8 threads on the Windows host; a 10-minute
  transcript takes a couple of minutes in the background.
- **License:** LFM2.5-350M is under the LFM Open License v1.0; llama.cpp is MIT.

The GGUF is downloaded from `LiquidAI/LFM2.5-350M-GGUF` at a pinned revision
and verified by SHA-256. Delete the `models/proofread` folder in the user data
directory to reclaim the space.

## Build

### Windows (the supported release target)

Requires Go 1.27.3+, MSYS2 UCRT64 and cgo. From PowerShell:

```powershell
.\scripts\build-windows.ps1
```

`mygo build` writes an installer and an executable under
`build/windows-amd64/`. The sherpa, onnxruntime and CrispASR DLLs are in
`resources/` and are copied next to the executable.

### Linux

```sh
CGO_ENABLED=1 go build .
```

The app links the sherpa/onnxruntime shared libraries from the Go module
cache during development, and loads the bundled CrispASR shared library from
`resources/linux-amd64/crispasr/`. Packaging for distribution still needs
those libraries copied beside the executable with an `$ORIGIN` runpath; the
Windows build is the first shipping target.

## Development switches

| Variable | Use |
| --- | --- |
| `EARSHOT_DEMO=1` | Show sample sessions, no models or audio devices |
| `EARSHOT_MODELS=/path` | Use a model folder instead of the user data one |
| `EARSHOT_SOURCE=system\|mic` | Force one capture source |
| `EARSHOT_SYSTEM_FILE=file.wav` | Feed a WAV as system audio (no loopback) |
| `EARSHOT_AUTORECORD=8s` | Start and stop a recording automatically |
| `EARSHOT_AUTOPLAY=1` | Play the new recording when the offline pass ends |
| `EARSHOT_CAPTURE=out.png` | Screenshot the window and exit |
| `EARSHOT_CAPTURE_AFTER=30s` | Wait before the screenshot |
| `EARSHOT_SHOW=export\|speakers\|settings\|setup\|proofread` | Open a page or dialog on launch |
| `EARSHOT_THEME=system\|dark\|light` | Force an appearance |
| `EARSHOT_SKIP_ENGINE=1` | Browse sessions without loading the models |
| `EARSHOT_AUTOPROOF=1` | Start proofreading the active session on launch (with `EARSHOT_SKIP_ENGINE`) |
| `EARSHOT_THREADS=3` | Inference threads; default is half the cores minus one, 2–6 |
| `EARSHOT_PROVIDER=cpu` | ONNX Runtime provider (`cpu` is fastest here; `directml` also works) |
| `EARSHOT_DIAR_SECONDS=180` | Diarization prefix; `0` diarizes the whole recording |
| `EARSHOT_DIAR_SHIFT=0.4` | Pyannote window shift; lower is finer and slower |
| `EARSHOT_DIAR_THRESHOLD=0.7` | Speaker clustering cutoff; higher merges more voices |
| `EARSHOT_PROOFREAD_MODEL=/path.gguf` | Use a proofreading model outside the user data folder |
| `EARSHOT_CRISPASR_DIR=dir` | Load the CrispASR shared library from another folder |
| `EARSHOT_LLAMA_BACKENDS=dir` | ggml CPU backend directory at run time (dev on Linux) |

On WSL, WSLg exposes the host microphone but not the host output mix;
run the Windows build on the host for real system audio.

## Performance

The live path is tuned for latency and CPU:

- **3 threads** (auto: `NumCPU/2 - 1`, clamped to 2–6). On an 8-logical-core
  host, 3 threads measured RTF 0.25–0.29; 4 threads 0.29–0.31, and 6–8 were
  slower. `EARSHOT_THREADS` overrides it.
- **Warm-up inference** after loading, so the first utterance does not pay
  for the cold speech-engine graph.
- **Silence trimming** before each decode. A padded 12.4 s utterance decodes
  in 2.6 s instead of 3.9 s once its 4 s of silence is cut.
- **0.35 s endpoint silence and a 6 s cap**, so a sentence produces its row
  about a second after it ends, and continuous speech at most once every few
  seconds. Pauses still cut segments at their natural endpoint.
- Speaker refinement diarizes at most the **first 3 minutes**: with the
  diarizer's own 8 threads and a 0.4 window shift, 5.3 minutes of audio went
  from **5 m 30 s** (0.1 shift, 4 threads) to **30 s** for the 3-minute prefix.
  Later rows are mapped through the live speaker clusters, so a one-hour
  session still refines in about half a minute.
  `EARSHOT_DIAR_SECONDS=0` runs the whole recording; `EARSHOT_DIAR_SHIFT`
  overrides the 0.4 default. A finer 0.25 shift is available for quality.
- The live-labelled transcript is saved **before** refinement starts, so a
  crash or a close during the pass never loses the text.
- The meter reads a locked ring inside its 20 fps drawing callback; level
  blocks no longer invalidate the whole window, leaving the main thread free
  for dragging and painting.
- Windows capture converts to 16 kHz mono inside miniaudio, in 20 ms blocks,
  which keeps the meter smooth without a second resample pass.

DirectML was tested and is slower on this host (RTF 0.36–0.48 vs 0.27 on CPU),
and the Windows sherpa build has no CUDA provider, so CPU remains the default.

## Diarization

- Online labels are provisional: a segment gets one CAM++ embedding (≥1 s),
  clustered at a 0.68 cosine threshold with a margin test so two close voices
  are not merged. Short utterances stay with the previous speaker.
- When a recording stops, pyannote 3.0 finds the real speaker turns on the
  system channel.
- Cohere Transcribe's word timestamps are kept as words. Each transcript row is split
  at the turn boundaries, so a VAD segment containing the end of one speaker
  and the start of the next becomes two rows with the right labels.
- A turn that the recognizer skipped (a recognizer given two voices can drop
  one) is re-transcribed on its own and inserted, so no speaker goes missing.
  Recovery is capped at six turns per pass; it is the only extra ASR work.
- Past the first three minutes, rows keep the online speaker identity, mapped
  onto the diarized voices by majority overlap in the prefix.
- Consecutive rows of the same speaker with short gaps are merged back into a
  readable paragraph.

## Models and licenses

- [Cohere Transcribe 2 Nano](https://huggingface.co/CohereLabs/cohere-transcribe-2.0-nano) — Apache 2.0
- [CrispASR](https://github.com/CrispStrobe/CrispASR) — MIT
- [Silero VAD](https://github.com/snakers4/silero-vad) — MIT
- [pyannote segmentation 3.0](https://huggingface.co/pyannote/segmentation-3.0) — MIT
- [3D-Speaker CAM++](https://github.com/modelscope/3D-Speaker) — Apache 2.0
- [LFM2.5-350M](https://huggingface.co/LiquidAI/LFM2.5-350M-GGUF) — LFM Open License v1.0
- [Liste di parole italiane](https://github.com/napolux/paroleitaliane) — MIT
- [english-words](https://github.com/dwyl/english-words) — Unlicense
- [llama.cpp](https://github.com/ggml-org/llama.cpp) — MIT
- [sherpa-onnx](https://github.com/k2-fsa/sherpa-onnx) — Apache 2.0
- [ONNX Runtime](https://github.com/microsoft/onnxruntime) — MIT
- [MyGo](https://github.com/egoist/mygo) — MIT
- [purego](https://github.com/ebitengine/purego) — Apache 2.0
- [malgo](https://github.com/gen2brain/malgo) — Unlicense
- [Geist Mono](https://vercel.com/font) — SIL Open Font License 1.1

## License

Earshot is released under the [MIT License](LICENSE). Bundled binaries and
model files keep their own licenses listed above; see
`resources/` for the CrispASR notices and `assets/fonts/OFL.txt` for the font.
