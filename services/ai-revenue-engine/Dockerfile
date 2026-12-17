FROM python:3.12-slim
WORKDIR /src
COPY pyproject.toml ./
COPY src ./src
RUN pip install --no-cache-dir .
EXPOSE 8083
CMD ["uvicorn", "ai_revenue_engine.main:app", "--host", "0.0.0.0", "--port", "8083"]
