FROM python:3.12-slim
WORKDIR /app
COPY painel-requirements.txt .
RUN python -m pip install --no-cache-dir --only-binary=:all: -r painel-requirements.txt && python -m pip check
COPY scripts/ ./scripts/
WORKDIR /app/scripts
ENV PYTHONDONTWRITEBYTECODE=1 PYTHONUNBUFFERED=1
USER 10001:10001
EXPOSE 8080
CMD ["gunicorn","--bind=0.0.0.0:8080","--workers=1","--threads=4","--timeout=60","lab:create_app()"]
