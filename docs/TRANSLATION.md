# Embedded translation for Linux amd64

The [installation steps](INSTALL.md#build-and-start) produce one executable. Run
`bash scripts/prepare-libretranslate.sh` before building it. Preparation needs
network access, Bash, curl, GNU coreutils, find, tar, gzip, xz, ar and unzip.
Every input, including both neural models, has a fixed URL and SHA-256 in
[libretranslate.lock](../scripts/libretranslate.lock). Set `WIP_ASSET_CACHE`
to a private absolute directory to reuse downloads between builds. All cached
inputs are verified again. Keep the generated `internal/server/libre/assets/runtime.tar.gz`
out of Git. A development build without the asset can display originals and
reports local translation as unavailable. Never distribute that build as an
offline release.

The [full verification command](tasks/WIP-65-verification.md#run-all-checks) builds a private release and runs both the isolated release test and the embedded translation checks. Use the direct commands below for focused embedded translation checks.

Run the following checks after preparing the payload. The release test needs
Bubblewrap, user namespaces and the x86-64 glibc libraries under `/lib64`.

```sh
export TMPDIR=/var/tmp GOTMPDIR=/var/tmp
CGO_ENABLED=0 go build -o wip ./cmd/wip
WIP_VERIFY_EMBEDDED=1 go test -count=1 ./internal/server/dashboard -run TestPlanTranslationOffline
WIP_RELEASE="$PWD/wip" CGO_ENABLED=0 go test -count=1 -v ./scripts
```

The test supervisor creates a clean filesystem and network namespace with only
loopback. It mounts the executable and the base glibc runtime. It creates two
synthetic plans per start, translates through the dashboard HTTP route, restarts
the server and repeats with new input in each direction. The browser requests
English to Russian. The same numbered POST can translate Russian to English with
`X-Wip-Translate: en` when using LibreTranslate. The same access and decision
checks apply. The test also checks that the private directories are removed.
The CLI test harness links its many short-lived service fixtures with the
`wiptest` build tag to omit model data from those fixtures.

## Choose a translation provider

The server reads `${XDG_CONFIG_HOME:-$HOME/.config}/wip/config.json` once at
startup for every session. With no file, an empty JSON object or
`"translation_provider": "libretranslate"`, translation runs locally. No text
is sent to Google. To opt in to remote translation, put this setting in the
JSON object and restart the server as its owner.

```json
{"translation_provider":"google"}
```

Keep the directory and file owned by the server user and writable only by that
user. Use a regular file, for example with mode 0600. A malformed file, an
unknown provider value or an unsafe file disables translation. Correct the
setting or remove it to return to the local default, then restart and reload
the page. Confirm the provider shown beside the language controls before
choosing Russian. Original never contacts a translator. Google receives the
[requested prose](WORKFLOW.md#read-a-plan-in-russian) over HTTPS. A provider
failure leaves the original visible and never selects another provider. For
local failures check the release payload and free space and execution
permissions in the temporary directory.

The embedded models translate one sentence at a time within each text
fragment. Each sentence can have up to 1,024 source tokens. Decoding must
reach the model’s end marker within 256 output tokens. Tokens are pieces
of words and punctuation. Longer paragraphs can span many sentences. If
either limit is exceeded, the request fails as a whole and the original
stays available. Split very long sentences before retrying. The server
ignores local translations saved before these checks were introduced.
Google cache entries are unaffected.

## Runtime and measurements

The fixed Python entry point reads only JSON on stdin. LibreTranslate's language
selection and formatting modules use the Argos Translate engine directly.
The server starts no HTTP translation service. A private interpreter runs with
isolated imports, an explicit environment and no model downloads. The bundled
MiniSBD files replace the Stanza tokenizers. The worker checks for both local
models and tokenizers before importing the engine. A cancelled request stops
the child. Each invocation uses a fresh mode-0700 directory under the server's
temporary directory, which must permit execution. The worker exits and the
server removes the directory after each request. Provision space for two
concurrent translations. A forced process kill can leave temporary files.

On the Linux amd64 test host the release binary was about 477 MiB. Each
extraction occupied about 699 MiB. First translation of a two-line plan took
5.4 seconds including extraction and model load, and 6.4 seconds with fresh
text after a restart. These measurements vary with CPU and storage.

## Components and redistribution

Keep upstream notices, copyright files and the two model READMEs with the
payload. The build preserves Python metadata and license files. The archive's
`licenses/` directory holds additional native library notices.

- [LibreTranslate 1.11.0](https://github.com/LibreTranslate/LibreTranslate),
  [MiniSBD 0.9.5](https://github.com/LibreTranslate/MiniSBD) and LexiLang 1.0.7
  use AGPLv3. Include the [license](https://github.com/LibreTranslate/LibreTranslate/blob/main/LICENSE),
  notices, corresponding source and build instructions when redistributing
  covered code. Review the scope of the combined distribution. If modified
  AGPL software is used over a network, offer its corresponding source to
  users as required by section 13.
- Argos Translate LT 1.12.1, CTranslate2 4.9.5 and ONNX Runtime 1.32.0 use
  MIT terms. SentencePiece 0.2.3 uses Apache 2.0. Preserve license and attribution
  notices. MiniSBD supplies both quantized Stanza sentence detectors.
- The standalone CPython 3.12.16 runtime includes the Python license and
  standard library notices. Retain the Python, NumPy and transitive package
  notices, including the licenses of bundled native libraries. The Debian
  GCC 14.2 runtime libraries carry GPL terms with the GCC Runtime Library
  Exception. Preserve the applicable exception and provide the corresponding
  library source as required. Keep the zlib notice.
- The [English and Russian Argos packages](https://docs.libretranslate.com/guides/supported_languages/)
  are both version 1.9, credited to Aleksey Kutashov. Both package READMEs list
  OPUS corpora including QED, whose notice restricts that corpus to research.
  The [maintainer's licensing discussion](https://community.libretranslate.com/t/model-licenses-for-argos-translate/2442)
  flags this specific pair. The index license alone does not establish model
  redistribution rights. Before redistribution or commercial use, resolve
  the model permissions or substitute cleared packages, update the pins and
  model identity and repeat the offline tests. This local build is not a
  redistribution clearance.
