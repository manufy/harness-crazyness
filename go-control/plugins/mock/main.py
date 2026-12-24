import json
import sys

VERSION = "1"


def main():
    try:
        raw_request = sys.stdin.readline()
        request = json.loads(raw_request)
    except (json.JSONDecodeError, OSError) as exc:
        print(json.dumps({"protocol_version": VERSION, "id": "", "error": f"JSON inválido: {exc}"}))
        return

    if not isinstance(request, dict):
        print(json.dumps({"protocol_version": VERSION, "id": "", "error": "la petición debe ser un objeto JSON"}))
        return

    request_id = request.get("id", "")
    if not isinstance(request_id, str):
        request_id = ""
    def respond_error(message):
        print(json.dumps({"protocol_version": VERSION, "id": request_id, "error": message}))

    if request.get("protocol_version", VERSION) != VERSION:
        respond_error("versión de protocolo no soportada")
        return

    messages = request.get("messages", [])
    if not isinstance(messages, list):
        respond_error("messages debe ser una lista")
        return
    latest_user_message = None
    for message in reversed(messages):
        if not isinstance(message, dict):
            respond_error("mensaje inválido")
            return
        if message.get("role") == "user":
            latest_user_message = message
            break
    if latest_user_message is None:
        respond_error("no se encontró un mensaje de usuario")
        return
    content = latest_user_message.get("content", [])
    if not isinstance(content, list):
        respond_error("el contenido del mensaje debe ser una lista")
        return
    if not content:
        respond_error("el contenido del mensaje no puede estar vacío")
        return

    text_parts = []
    image_count = 0
    for part in content:
        if not isinstance(part, dict):
            respond_error("parte de contenido inválida")
            return
        if part.get("type") == "text":
            text = part.get("text", "")
            if not isinstance(text, str):
                respond_error("el contenido de texto debe ser una cadena")
                return
            text_parts.append(text)
        elif part.get("type") == "image":
            image_count += 1
        else:
            respond_error("tipo de contenido no soportado")
            return
    user_text = " ".join(text_parts).strip()
    suffix = f" (prueba simulada; {image_count} imagen(es) recibida(s))" if image_count else " (respuesta simulada)"
    answer = f"Hola. He recibido: {user_text}{suffix}" if user_text else f"Hola.{suffix}"

    print(json.dumps({
        "protocol_version": VERSION,
        "id": request_id,
        "message": {"role": "assistant", "content": [{"type": "text", "text": answer}]},
    }, ensure_ascii=False))


if __name__ == "__main__":
    main()
