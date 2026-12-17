"""Health-only process. Scoring waits for an explicit GO."""

from fastapi import FastAPI

app = FastAPI(
    title="CONVERO ai-revenue-engine",
    version="0.0.0",
    description="Isolated skeleton. No revenue logic.",
)


@app.get("/health")
def health() -> dict[str, str]:
    return {"status": "ok", "service": "ai-revenue-engine"}
