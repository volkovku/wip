"""Private, one-shot LibreTranslate text worker. No HTTP or model discovery."""
import json
from pathlib import Path
import sys

sys.path.insert(0, str(Path.cwd() / "engine"))

# Reject incomplete packages before Argos can try to fetch a tokenizer.
for lang, other in (("en", "ru"), ("ru", "en")):
    package = Path("models") / f"translate-{lang}_{other}-1_9"
    for required in ("model/model.bin", "sentencepiece.model", f"minisbd/{lang}.onnx"):
        if not (package / required).is_file():
            raise SystemExit("Missing translation data")

from libretranslate.language import (
    get_language_with_fallback, improve_translation_formatting, load_languages,
)

from types import SimpleNamespace

import ctranslate2
from argostranslate import settings


class CheckedTranslator:
    """Check each sentence before Argos merges its decoded output."""

    def __init__(self, path):
        self.engine = ctranslate2.Translator(
            str(path), device=settings.device,
            inter_threads=settings.inter_threads, intra_threads=settings.intra_threads,
        )

    def translate_batch(self, sentences, **options):
        # The pinned engine normally truncates a long input without an error.
        if any(not tokens or len(tokens) > 1024 for tokens in sentences):
            raise SystemExit("Invalid translation input length")
        results = self.engine.translate_batch(
            sentences, max_input_length=0, max_decoding_length=256,
            return_end_token=True, **options,
        )
        if len(results) != len(sentences):
            raise SystemExit("Missing translated sentence")

        checked = []
        for result in results:
            # Both pinned models use </s>. A decoder cutoff omits it.
            tokens, = result.hypotheses
            if len(tokens) < 2 or tokens[-1] != "</s>":
                raise SystemExit("Incomplete translated sentence")
            checked.append(SimpleNamespace(hypotheses=[tokens[:-1]], scores=result.scores))
        return checked


target = sys.argv[1]
source = "ru" if target == "en" else "en"
languages = load_languages()
src = get_language_with_fallback(source, languages)
dst = get_language_with_fallback(target, languages)
translator = src.get_translation(dst)
# Argos LT 1.12.1 wraps its package in a paragraph cache. Supply the checked
# engine before the package lazily constructs the default one.
package = translator.underlying
package.translator = CheckedTranslator(package.pkg.package_path / "model")

result = []
for text in json.load(sys.stdin):
    translated = translator.translate(text)
    if not translated.strip():
        raise SystemExit("Empty result")
    result.append(improve_translation_formatting(text, translated))
json.dump(result, sys.stdout, ensure_ascii=False)
