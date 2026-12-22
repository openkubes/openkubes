FROM python:3.13-alpine

WORKDIR /app
COPY server.py /app/server.py

USER 65532:65532
ENTRYPOINT ["python", "/app/server.py", "--host", "127.0.0.1", "--port", "8080"]
