//go:build !linux

package lifecycle

func newArtifactBackend(ArtifactOptions) (artifactBackend, error) {
	return nil, ErrArtifactUnavailable
}
