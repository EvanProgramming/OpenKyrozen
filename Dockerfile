# OpenKyrozen Docker Image
# Build:  docker build -t openkyrozen .
# Run:    docker run -e KYROZEN_SERVER_TOKEN -p 127.0.0.1:8000:8000 -v kyrozen-data:/data openkyrozen

FROM python:3.12-slim

WORKDIR /app

# Install system dependencies
RUN apt-get update && apt-get install -y --no-install-recommends \
    git \
    && rm -rf /var/lib/apt/lists/*

# Copy requirements first for layer caching
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt
RUN pip install --no-cache-dir fastapi uvicorn

# Copy application code
COPY . .
RUN pip install --no-cache-dir --no-deps .

# Keep the SQLite source of truth and its derived index under one explicit,
# non-root-writable data directory. A named Docker volume mounted at /data is
# therefore sufficient to survive container replacement.
ENV KYROZEN_DB_PATH=/data/openkyrozen.sqlite3 \
    KYROZEN_VECTOR_PATH=/data/chroma_index

RUN useradd --create-home --uid 10001 --shell /usr/sbin/nologin kyrozen \
    && install -d -o kyrozen -g kyrozen /data \
    && chown -R kyrozen:kyrozen /app

USER kyrozen

VOLUME ["/data"]

# Expose the API port
EXPOSE 8000

HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 \
    CMD python -c "import os, urllib.request; token = os.environ.get('KYROZEN_SERVER_TOKEN', '').strip(); req = urllib.request.Request('http://127.0.0.1:8000/api/health', headers={'Authorization': 'Bearer ' + token} if token else {}); urllib.request.urlopen(req, timeout=3).close()"

# Default: run the HTTP API
CMD ["kyrozen-api", "--project", "/app", "--host", "0.0.0.0", "--port", "8000"]
