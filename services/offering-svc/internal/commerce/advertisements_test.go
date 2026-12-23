package commerce

import "testing"

func TestValidAdvertisementHref(t *testing.T) {
	t.Parallel()
	for _, href := range []string{"/app/offerings/water-can", "/app/offerings", "/app", "/app?source=notice", "/app/offerings?category=home#nearby", "https://example.com/offer"} {
		if !ValidAdvertisementHref(href) {
			t.Fatalf("rejected valid href %q", href)
		}
	}
	for _, href := range []string{"", "http://example.com", "javascript:alert(1)", "/operator/advertisements", "https://user@example.com", "/app/../secret", "/app/%2e%2e/settings", "/app/%5csettings", " /app/offerings"} {
		if ValidAdvertisementHref(href) {
			t.Fatalf("accepted invalid href %q", href)
		}
	}
}

func TestAdvertisementImageType(t *testing.T) {
	t.Parallel()
	if kind, ok := AdvertisementImageType([]byte{0xff, 0xd8, 0xff, 0x00}); !ok || kind != "image/jpeg" {
		t.Fatalf("jpeg = %q %v", kind, ok)
	}
	if _, ok := AdvertisementImageType([]byte("not-an-image")); ok {
		t.Fatal("accepted a non-image payload")
	}
	if validAdvertisementImage([]byte{0xff, 0xd8, 0xff, 0x00}, "image/jpeg") {
		t.Fatal("accepted a truncated creative")
	}
}

func TestSeedAdvertisementImagesAreSupported(t *testing.T) {
	t.Parallel()
	for _, seed := range platformAdvertisementSeeds {
		image, err := advertisementSeedFS.ReadFile(seed.File)
		if err != nil {
			t.Fatal(err)
		}
		if kind, ok := AdvertisementImageType(image); !ok || len(image) > MaxAdvertisementImage || !validAdvertisementImage(image, kind) {
			t.Fatalf("seed %s is not a usable image", seed.Key)
		}
		if !ValidAdvertisementHref(seed.Href) || !validAdvertisementTitle(seed.Title) {
			t.Fatalf("seed %s has an invalid destination", seed.Key)
		}
	}
}
