"""Tells how much of one image is found unchanged in another.

Local features line the images up first, so a copy is recognized after it was
resized, cropped, rotated, mirrored or pasted into a bigger picture. The pixels
of the shared area are compared after that, which shows added text and edits.
"""

import hashlib
import io
from collections import OrderedDict
from concurrent.futures import ThreadPoolExecutor
from dataclasses import dataclass
from threading import Lock

import cv2
import numpy as np
from PIL import Image, ImageOps

# Images are compared at this size of their longer side.
MAX_SIDE = 512
MAX_FEATURES = 1000
# Fewer matching points than this can line up by accident.
MIN_MATCHES = 8
# Side of the window in which the structure of two images is compared.
WINDOW = 16
# Contrast below this is compression noise on a flat area.
FLAT_VARIANCE = 20.0
# Below this share of area with content there is nothing to compare.
MIN_CONTENT = 0.01
# Images whose features are kept in memory, about 0.6 MB each.
CACHE_SIZE = 300

# OpenCV would otherwise start a thread per core for each of our threads.
cv2.setNumThreads(1)
_pool = ThreadPoolExecutor(max_workers=4, thread_name_prefix="compare")


@dataclass
class Features:
    """A shrunken grayscale image and its distinctive points."""

    gray: np.ndarray
    points: np.ndarray
    descriptors: np.ndarray | None


def _extract(gray: np.ndarray) -> Features:
    sift = cv2.SIFT_create(nfeatures=MAX_FEATURES, contrastThreshold=0.02)
    keypoints, descriptors = sift.detectAndCompute(gray, None)
    if descriptors is not None:
        # RootSIFT: more reliable distances for the same descriptors.
        total = np.maximum(descriptors.sum(axis=1, keepdims=True), 1e-6)
        descriptors = np.sqrt(descriptors / total).astype(np.float32)
    points = np.array([k.pt for k in keypoints], np.float32).reshape(-1, 2)
    return Features(gray, points, descriptors)


def _prepare(image: Image.Image) -> Features:
    image = ImageOps.exif_transpose(image).convert("RGBA")
    # Enlarging a tiny image adds nothing, so it is only ever shrunk.
    image.thumbnail((MAX_SIDE, MAX_SIDE), Image.Resampling.LANCZOS)
    flat = Image.new("RGBA", image.size, "white")
    flat.alpha_composite(image)
    return _extract(np.asarray(flat.convert("L")))


def _align(a: Features, b: Features) -> np.ndarray | None:
    """Find the affine transform that puts b on top of a."""
    if a.descriptors is None or b.descriptors is None or len(a.points) < 2:
        return None
    pairs = cv2.BFMatcher().knnMatch(b.descriptors, a.descriptors, k=2)
    matches = [m for m, other in pairs if m.distance < 0.8 * other.distance]
    if len(matches) < MIN_MATCHES:
        return None
    transform, inliers = cv2.estimateAffine2D(
        b.points[[m.queryIdx for m in matches]],
        a.points[[m.trainIdx for m in matches]],
        method=cv2.RANSAC,
        ransacReprojThreshold=3,
        maxIters=2000,
        confidence=0.999,
    )
    if transform is None or int(inliers.sum()) < MIN_MATCHES:
        return None
    # Real copies are not squeezed much in one direction.
    longer, shorter = np.linalg.svd(transform[:, :2], compute_uv=False)
    if shorter < 0.1 or longer > 10 or longer / shorter > 1.6:
        return None
    return transform


def _stretch(a: Features, b: Features) -> np.ndarray | None:
    """Put b on a as a whole, for pictures too plain to have features."""
    (height, width), (b_height, b_width) = a.gray.shape, b.gray.shape
    if abs(np.log((width * b_height) / (height * b_width))) > 0.03:
        return None
    return np.array([[width / b_width, 0, 0], [0, height / b_height, 0]], np.float64)


def _fit_line(source: np.ndarray, target: np.ndarray) -> tuple[float, float]:
    """Return the gain and offset that turn source into target."""
    source_mean, target_mean = float(source.mean()), float(target.mean())
    variance = float(source.var())
    if variance < 1:
        return 1.0, 0.0
    gain = float(((source - source_mean) * (target - target_mean)).mean()) / variance
    return gain, target_mean - gain * source_mean


def _match_brightness(source: np.ndarray, target: np.ndarray) -> tuple[float, float]:
    """Like _fit_line, but not skewed by the parts that were edited."""
    gain, offset = _fit_line(source, target)
    error = np.abs(gain * source + offset - target)
    same = error <= np.percentile(error, 70)
    gain, offset = _fit_line(source[same], target[same])
    return (gain, offset) if 0.4 <= gain <= 2.5 else (1.0, 0.0)


def _overlap_score(a: Features, b: Features, transform: np.ndarray) -> float:
    height, width = a.gray.shape
    scale = float(np.sqrt(abs(np.linalg.det(transform[:, :2]))))
    first, second = a.gray.astype(np.float32), b.gray.astype(np.float32)

    # Give both the same sharpness before comparing them.
    if scale < 0.95:
        second = cv2.GaussianBlur(second, (0, 0), 0.5 * (1 / scale - 1) + 0.01)
    elif scale > 1.05:
        first = cv2.GaussianBlur(first, (0, 0), 0.5 * (scale - 1) + 0.01)
    shared = cv2.warpAffine(np.ones_like(second), transform, (width, height)) > 0.99
    second = cv2.warpAffine(second, transform, (width, height))
    first = cv2.GaussianBlur(first, (0, 0), 1.5)
    second = cv2.GaussianBlur(second, (0, 0), 1.5)
    if np.count_nonzero(shared) < WINDOW * WINDOW:
        return 0.0
    gain, offset = _match_brightness(second[shared], first[shared])
    second = gain * second + offset

    # Structural similarity in a window around every pixel of the shared area.
    mask = shared.astype(np.float32)

    def mean(values: np.ndarray) -> np.ndarray:
        return cv2.boxFilter(values * mask, -1, (WINDOW, WINDOW))

    weight = np.maximum(mean(np.ones_like(first)), 1e-3)
    mean_a, mean_b = mean(first) / weight, mean(second) / weight
    var_a = np.maximum(mean(first * first) / weight - mean_a**2, 0)
    var_b = np.maximum(mean(second * second) / weight - mean_b**2, 0)
    covariance = mean(first * second) / weight - mean_a * mean_b
    structure = (2 * covariance + 40) / (var_a + var_b + 40)
    same = (structure > 0.6) & (np.abs(mean_a - mean_b) < 30)

    # Empty background looks the same in every image and proves nothing.
    content = shared & ((var_a > FLAT_VARIANCE) | (var_b > FLAT_VARIANCE) | ~same)
    if np.count_nonzero(content) < MIN_CONTENT * np.count_nonzero(shared):
        return 0.0
    unchanged = float(same[content].mean())

    area, area_a = np.count_nonzero(shared), width * height
    area_b = b.gray.size * scale**2
    of_smaller = min(1.0, area / min(area_a, area_b))
    of_larger = min(1.0, area / max(area_a, area_b))
    # A small detail or one panel of a collage is less of a duplicate, even
    # though all of it is found in the other image.
    return float(unchanged * of_smaller * min(1.0, 0.7 + 0.5 * of_larger))


def _score(image: Features, mirrored: Features, candidate: Features) -> float:
    transform = _align(image, candidate)
    if transform is None:
        transform = _stretch(image, candidate) if len(image.points) < 50 else None
    score = 0.0 if transform is None else _overlap_score(image, candidate, transform)
    if score >= 0.9:
        return score
    transform = _align(mirrored, candidate)
    if transform is None:
        return score
    return max(score, _overlap_score(mirrored, candidate, transform))


class FeatureCache:
    """Keeps the features of the images that were used last."""

    def __init__(self, size: int):
        self._size = size
        self._items: OrderedDict[str, Features] = OrderedDict()
        self._lock = Lock()

    def get(self, key: str) -> Features | None:
        with self._lock:
            if key in self._items:
                self._items.move_to_end(key)
            return self._items.get(key)

    def put(self, key: str, features: Features) -> None:
        with self._lock:
            self._items[key] = features
            self._items.move_to_end(key)
            while len(self._items) > self._size:
                self._items.popitem(last=False)


_cache = FeatureCache(CACHE_SIZE)


def _load(key: str, data: bytes) -> Features:
    features = _cache.get(key)
    if features is None:
        with Image.open(io.BytesIO(data)) as image:
            features = _prepare(image)
        _cache.put(key, features)
    return features


def _load_mirrored(key: str, features: Features) -> Features:
    key += ":mirrored"
    mirrored = _cache.get(key)
    if mirrored is None:
        mirrored = _extract(cv2.flip(features.gray, 1))
        _cache.put(key, mirrored)
    return mirrored


def compare(
    data: bytes, keys: list[str], files: dict[str, bytes]
) -> tuple[dict[str, float], list[str]]:
    """Tell how much of an image each candidate shares, from 0 to 1.

    Candidates are named by the SHA-256 of their file. Those whose features are
    not cached need their file. Returns the scores and the keys that lack one.
    """
    key = hashlib.sha256(data).hexdigest()
    image = _load(key, data)
    mirrored = _load_mirrored(key, image)

    def score(candidate: str) -> float | None:
        if candidate in files:
            features = _load(candidate, files[candidate])
        else:
            features = _cache.get(candidate)
        return None if features is None else _score(image, mirrored, features)

    results = dict(zip(keys, _pool.map(score, keys)))
    missing = [name for name, value in results.items() if value is None]
    return {n: v for n, v in results.items() if v is not None}, missing
