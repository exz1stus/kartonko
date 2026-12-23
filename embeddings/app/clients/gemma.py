"""EmbeddingGemma 2 client - loads and manages the multilingual image-text model."""

import logging

import torch
from PIL import Image
from transformers import AutoModel, AutoProcessor

from app.clients.language import PHRASES, is_cyrillic
from app.config import Settings, get_device

logger = logging.getLogger(__name__)

# The model was trained with a task prompt in front of search queries. Images
# are embedded without one.
QUERY_PROMPT = "task: search result | query: "
IMAGE_PLACEHOLDER = "<|image|>"
MAX_TEXT_TOKENS = 512


class GemmaClient:
    """Wrapper around EmbeddingGemma 2 producing normalized embeddings."""

    def __init__(self, settings: Settings):
        self.settings = settings
        self._model = None
        self._processor = None
        self._cyrillic_offset: torch.Tensor | None = None
        self._device: str = get_device(settings)
        # Never float16: the model overflows it and returns broken embeddings.
        half = self._device == "cuda" and torch.cuda.is_bf16_supported()
        self._dtype = torch.bfloat16 if half else torch.float32

    @property
    def device(self) -> str:
        return self._device

    def load(self) -> None:
        """Load the model and its processor unless they are loaded already."""
        if self._model is not None:
            return
        name = self.settings.embedding_model
        revision = self.settings.embedding_revision
        logger.info(f"Loading '{name}' on {self._device}...")
        self._processor = AutoProcessor.from_pretrained(name, revision=revision)
        self._model = (
            AutoModel.from_pretrained(
                name,
                revision=revision,
                dtype=self._dtype,
                audio_config=None,  # Only text and images are embedded.
                # Do not fetch optimized GPU code from the Hub at run time.
                use_kernels=False,
            )
            .to(self._device)
            .eval()
        )
        logger.info("Model loaded")

    @property
    def dimension(self) -> int:
        """Length of the embeddings this model produces."""
        self.load()
        return self._model.config.text_config.embedding_dim

    def _encode(self, **inputs) -> torch.Tensor:
        """Mean-pool the token embeddings of a batch and normalize them."""
        self.load()
        batch = self._processor(padding=True, return_tensors="pt", **inputs)
        batch = batch.to(self._device)
        if "pixel_values" in batch:
            batch["pixel_values"] = batch["pixel_values"].to(self._dtype)
        with torch.inference_mode():
            tokens = self._model(**batch).last_hidden_state.float()
        mask = batch["attention_mask"].unsqueeze(-1).float()
        pooled = (tokens * mask).sum(dim=1) / mask.sum(dim=1)
        return torch.nn.functional.normalize(pooled, dim=-1)

    def _encode_queries(self, texts: list[str]) -> torch.Tensor:
        return self._encode(
            text=[QUERY_PROMPT + text for text in texts],
            truncation=True,
            max_length=MAX_TEXT_TOKENS,
        )

    def get_image_embedding(self, image: Image.Image) -> list[float]:
        """Generate normalized embedding for a single image."""
        return self.get_image_embeddings_batch([image])[0]

    def get_image_embeddings_batch(
        self, images: list[Image.Image]
    ) -> list[list[float]]:
        """Generate normalized embeddings for multiple images."""
        if not images:
            return []
        embeddings = self._encode(
            text=[IMAGE_PLACEHOLDER] * len(images),
            images=[[image] for image in images],
        )
        return embeddings.cpu().tolist()

    def _get_cyrillic_offset(self) -> torch.Tensor:
        """Shift from Cyrillic to English text embeddings, computed once."""
        if self._cyrillic_offset is None:
            english, *cyrillic = (
                self._encode_queries(list(phrases)).mean(dim=0)
                for phrases in zip(*PHRASES)
            )
            self._cyrillic_offset = english - torch.stack(cyrillic).mean(dim=0)
        return self._cyrillic_offset

    def get_text_embedding(self, text: str) -> list[float]:
        """Generate normalized embedding for a text query in any language."""
        embedding = self._encode_queries([text])[0]
        if is_cyrillic(text):
            embedding = torch.nn.functional.normalize(
                embedding + self._get_cyrillic_offset(), dim=0
            )
        return embedding.cpu().tolist()

    def close(self) -> None:
        """Clean up model resources."""
        self._model = None
        self._processor = None
        self._cyrillic_offset = None
        if torch.cuda.is_available():
            torch.cuda.empty_cache()
        logger.info("Model unloaded")
