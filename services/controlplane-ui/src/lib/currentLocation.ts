export function readCurrentLocation(): Promise<GeolocationCoordinates> {
  return new Promise((resolve, reject) => {
    if (!navigator.geolocation) {
      reject(new Error("Location is not available in this browser."));
      return;
    }
    navigator.geolocation.getCurrentPosition(
      position => resolve(position.coords),
      () => reject(new Error("We could not read your location. Allow location access and try again.")),
      { enableHighAccuracy: true, maximumAge: 60000, timeout: 15000 }
    );
  });
}
