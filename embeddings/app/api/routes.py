"""API route definitions and dependency injection."""

import logging
from functools import lru_cache
from typing import Annotated

from fastapi import APIRouter, Depends, File, Form, HTTPException, UploadFile
from PIL import Image

from app.clients.gemma import GemmaClient
from app.clients.qdrant import QdrantVectorRepository
from app.config import Settings, get_settings
from app.protocols import EmbeddingService, SearchService, VectorRepository
from app.services.comparison import compare
from app.services.embeddings import ModelEmbeddingService
from app.services.search import VectorSearchService

logger = logging.getLogger(__name__)

router = APIRouter()


# Dependency providers. FastAPI calls dependencies for every request, so these
# must be process-scoped: constructing a GemmaClient per request makes its lazy
# model load happen per request as well.
@lru_cache(maxsize=1)
def get_model_client() -> GemmaClient:
    return GemmaClient(get_settings())


@lru_cache(maxsize=1)
def get_vector_repository() -> VectorRepository:
    return QdrantVectorRepository(get_settings(), get_model_client().dimension)


def get_embedding_service(
    model_client: Annotated[GemmaClient, Depends(get_model_client)],
) -> EmbeddingService:
    return ModelEmbeddingService(model_client)


def get_search_service(
    embedding_service: Annotated[EmbeddingService, Depends(get_embedding_service)],
    vector_repository: Annotated[VectorRepository, Depends(get_vector_repository)],
) -> SearchService:
    return VectorSearchService(embedding_service, vector_repository)


# Image processing helper
async def read_image(file: UploadFile) -> Image.Image:
    """Read and validate uploaded image file."""
    try:
        image = Image.open(file.file if hasattr(file, "file") else file).convert("RGB")
        return image
    except Exception as e:
        logger.error(f"Failed to read image: {e}")
        raise HTTPException(status_code=400, detail=f"Invalid image file: {e}")


# Routes
@router.get("/health")
async def health_check(settings: Annotated[Settings, Depends(get_settings)]):
    """Health check endpoint."""
    return {
        "status": "ok",
        "device": settings.embedding_device,
        "model": settings.embedding_model,
    }


@router.post("/embeddings")
async def generate_embedding(
    file: Annotated[UploadFile, File(...)],
    embedding_service: Annotated[EmbeddingService, Depends(get_embedding_service)],
):
    """Generate embedding for an uploaded image."""
    image = await read_image(file)
    embedding = await embedding_service.generate(image)
    return {"embedding": embedding, "dimension": len(embedding)}


@router.post("/embeddings/query")
async def generate_embedding_query(
    query: str,
    embedding_service: Annotated[EmbeddingService, Depends(get_embedding_service)],
):
    """Generate vector from string query"""
    embedding = await embedding_service.generate_query(query)
    return {"embedding": embedding, "dimension": len(embedding)}


@router.post("/embeddings/text")
async def generate_embedding_text(
    text: str,
    embedding_service: Annotated[EmbeddingService, Depends(get_embedding_service)],
):
    """Generate embedding for a text query."""
    embedding = await embedding_service.generate_query(text)
    return {"embedding": embedding, "dimension": len(embedding)}


@router.post("/embeddings/batch")
async def generate_embeddings_batch(
    files: Annotated[list[UploadFile], File(...)],
    embedding_service: Annotated[EmbeddingService, Depends(get_embedding_service)],
):
    """Generate embeddings for multiple images."""
    images = [await read_image(f) for f in files]
    embeddings = await embedding_service.generate_batch(images)
    return {
        "embeddings": [
            {"filename": f.filename, "embedding": emb}
            for f, emb in zip(files, embeddings)
        ]
    }


@router.get("/vectors/{image_id}")
async def get_embedding(
    image_id: int,
    vector_repository: Annotated[VectorRepository, Depends(get_vector_repository)],
):
    """Return the stored embedding of an image."""
    embedding = vector_repository.get(image_id)
    if embedding is None:
        raise HTTPException(status_code=404, detail="Image has no embedding")
    return {"embedding": embedding, "dimension": len(embedding)}


@router.put("/vectors/{image_id}")
async def upsert_embedding(
    image_id: int,
    embedding: list[float],
    vector_repository: Annotated[VectorRepository, Depends(get_vector_repository)],
):
    """Generate embedding and upsert to Qdrant."""
    vector_repository.upsert(embedding, image_id, {"image_id": image_id})
    return {"status": "upserted", "image_id": image_id}


@router.delete("/vectors/{image_id}")
async def delete_embedding(
    image_id: int,
    vector_repository: Annotated[VectorRepository, Depends(get_vector_repository)],
):
    """Delete embedding from Qdrant."""
    vector_repository.delete(image_id)
    return {"status": "deleted", "image_id": image_id}


@router.post("/search/vector")
async def search_by_vector(
    embedding: list[float],
    search_service: Annotated[SearchService, Depends(get_search_service)],
    limit: int = 10,
    score_threshold: float = 0.2,
):
    """Search for similar images by embedding vector."""
    results = await search_service.search_by_vector(embedding, limit, score_threshold)
    return {"results": results}


@router.post("/search/image")
async def search_by_image(
    file: Annotated[UploadFile, File(...)],
    search_service: Annotated[SearchService, Depends(get_search_service)],
    limit: int = 10,
    score_threshold: float = 0.7,
):
    """Search similar images by uploading an image."""
    image = await read_image(file)
    results = await search_service.search_by_image(image, limit, score_threshold)
    return {"results": results}


# Not async, so that comparing does not block other requests.
@router.post("/images/compare")
def compare_images(
    file: Annotated[UploadFile, File(...)],
    keys: Annotated[list[str], Form(...)],
    candidates: Annotated[list[UploadFile] | None, File()] = None,
):
    """Tell how much of an image each candidate shares, even if it was edited.

    `keys` are the SHA-256 hashes of the candidates. Send them alone first, and
    then again for the ones in `missing`, with files that have the key as name.
    """
    files = {c.filename or "": c.file.read() for c in candidates or []}
    try:
        scores, missing = compare(file.file.read(), keys, files)
    except (OSError, ValueError, Image.DecompressionBombError) as e:
        raise HTTPException(status_code=400, detail=f"Invalid image file: {e}")
    return {"scores": scores, "missing": missing}
