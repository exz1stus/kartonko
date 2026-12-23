"""Configuration management using Pydantic Settings."""

import re
from functools import lru_cache
from pathlib import Path

from pydantic_settings import BaseSettings, SettingsConfigDict


class Settings(BaseSettings):
    """Application settings loaded from environment variables."""

    model_config = SettingsConfigDict(
        env_file=Path(__file__).parent.parent / ".env",
        env_file_encoding="utf-8",
        case_sensitive=False,
        extra="ignore",
    )

    # Service
    host: str = "0.0.0.0"
    log_level: str = "INFO"

    # Model. Each model gets its own Qdrant collection, because vectors of
    # different models cannot be compared. Run deploy/reembed.sql after a change.
    embedding_model: str = "google/embeddinggemma-2"
    embedding_revision: str = "f9972ac22e696a105c482202646979e33e4b5a1e"
    embedding_device: str = "auto"  # auto, cuda, cpu

    # Qdrant
    qdrant_host: str = "qdrant"
    qdrant_port: int = 6333
    qdrant_distance: str = "cosine"

    # API
    api_prefix: str = "/api/v1"

    @property
    def qdrant_collection(self) -> str:
        model = self.embedding_model.rsplit("/", 1)[-1]
        return "images_" + re.sub(r"[^a-z0-9]+", "_", model.lower())


@lru_cache
def get_settings() -> Settings:
    """Get cached settings instance."""
    return Settings()


def get_device(settings: Settings | None = None) -> str:
    """Resolve device from settings or auto-detect."""
    if settings is None:
        settings = get_settings()

    if settings.embedding_device == "auto":
        try:
            import torch

            return "cuda" if torch.cuda.is_available() else "cpu"
        except ImportError:
            return "cpu"
    return settings.embedding_device
