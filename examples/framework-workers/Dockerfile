ARG PYTHON_BASE=python:3.12.16-slim-bookworm@sha256:1475c4f5b6bcb7d35e57661d6f5d7429ec4041275633c15f2b49350ac898276d
FROM ${PYTHON_BASE}
ARG FRAMEWORK
ENV PYTHONDONTWRITEBYTECODE=1 PYTHONUNBUFFERED=1 HOME=/tmp \
    LANGSMITH_TRACING=false LANGCHAIN_TRACING_V2=false PYDANTIC_AI_NO_BANNER=1 OTEL_SDK_DISABLED=true CREWAI_DISABLE_TELEMETRY=true CREWAI_TRACING_ENABLED=false
WORKDIR /app
COPY ${FRAMEWORK}/requirements.txt .
RUN pip install --no-cache-dir --require-hashes -r requirements.txt
COPY --chmod=0444 worker.py model_gateway.py ./
COPY --chmod=0444 ${FRAMEWORK}/application.py .
USER 10001:10001
COPY --chmod=0555 paradise-runtime /app/runtime
COPY --chmod=0444 start.py .
ENTRYPOINT ["python", "/app/start.py"]
