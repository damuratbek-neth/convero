"""Health route. Scoring lives in the cascade modules and does not send messages."""

from fastapi import FastAPI

app = FastAPI(
    title="CONVERO ai-revenue-engine",
    version="0.0.0",
    description="Revenue cascade. No bulk messaging, broadcasts, or automatic direct messages.",
)


@app.get("/health")
def health() -> dict[str, str]:
    return {"status": "ok", "service": "ai-revenue-engine"}
