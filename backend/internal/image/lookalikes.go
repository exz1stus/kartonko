package image

import "context"

// sameHashDistance is how far the hashes of a picture and its recompressed copy
// usually are apart at most. Skipping an image without asking needs more
// certainty than similarHashDistance.
const sameHashDistance = 2

// Lookalikes finds an image that the viewer can find for each perceptual hash that is as
// good as equal. It is a cheap hint: only a DuplicateFinder compares the images.
func Lookalikes(ctx context.Context, images ImageRepository, hashes map[string]int64) (map[string]uint, error) {
	found := make(map[string]uint)
	if len(hashes) == 0 {
		return found, nil
	}
	fingerprints, err := images.Fingerprints(ctx)
	if err != nil {
		return nil, err
	}
	for key, hash := range hashes {
		closest := similarHashDistance + 1
		for _, image := range fingerprints {
			if image.PerceptualHash == nil {
				continue
			}
			if distance := hashDistance(hash, *image.PerceptualHash); distance < closest {
				closest = distance
				found[key] = image.ID
			}
		}
	}
	return found, nil
}
