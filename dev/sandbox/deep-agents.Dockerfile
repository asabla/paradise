FROM python:3.15.2-slim-trixie@sha256:08a4c22c92b79ec821a7ad49768480039ee5b7accac3955228e75366e30abc8e
ENV PYTHONDONTWRITEBYTECODE=1 HOME=/tmp LANGSMITH_TRACING=false OTEL_SDK_DISABLED=true
WORKDIR /opt/paradise
COPY requirements.txt .
RUN pip install --no-cache-dir --require-hashes -r requirements.txt
COPY --chmod=0444 application.py whole_session.py ./
RUN printf '#!/bin/sh\nexec /usr/local/bin/python -I /opt/paradise/start.py "$@"\n' > /usr/local/bin/paradise-document && chmod 0555 /usr/local/bin/paradise-document
COPY --chmod=0444 start.py .
USER 10001:10001
