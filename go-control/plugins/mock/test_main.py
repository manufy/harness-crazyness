import json
import subprocess
import sys
import unittest
from pathlib import Path


PLUGIN = Path(__file__).with_name("main.py")


def run_plugin(request):
    result = subprocess.run(
        [sys.executable, str(PLUGIN)],
        input=json.dumps(request),
        capture_output=True,
        text=True,
        check=True,
    )
    return json.loads(result.stdout)


class MockPluginTests(unittest.TestCase):
    def test_only_echoes_latest_user_turn(self):
        response = run_plugin({
            "protocol_version": "1",
            "id": "request-1",
            "messages": [
                {"role": "system", "content": [{"type": "text", "text": "private instructions"}]},
                {"role": "user", "content": [{"type": "text", "text": "old prompt"}]},
                {"role": "assistant", "content": [{"type": "text", "text": "old answer"}]},
                {"role": "user", "content": [{"type": "text", "text": "current prompt"}]},
            ],
        })

        text = response["message"]["content"][0]["text"]
        self.assertIn("current prompt", text)
        for earlier_text in ("private instructions", "old prompt", "old answer"):
            self.assertNotIn(earlier_text, text)

    def test_rejects_missing_user_message_and_non_object_requests(self):
        response = run_plugin({
            "protocol_version": "1",
            "id": "request-2",
            "messages": [{"role": "system", "content": [{"type": "text", "text": "not a user"}]}],
        })
        self.assertIn("no se encontró un mensaje de usuario", response["error"])

        response = run_plugin(["not", "an", "object"])
        self.assertIn("la petición debe ser un objeto JSON", response["error"])

    def test_rejects_content_without_supported_text_or_image(self):
        response = run_plugin({
            "protocol_version": "1",
            "id": "request-3",
            "messages": [{"role": "user", "content": [{"type": "audio"}]}],
        })
        self.assertIn("tipo de contenido no soportado", response["error"])


if __name__ == "__main__":
    unittest.main()
