import { describe, expect, it } from "vitest";
import { featureCollectionBounds, formatCenterCoordinates, zoneCenterCoordinates, zoneFeatureCollection } from "./records-map.js";

describe("registry map data", () => {
  const zones = [
    {
      id: "zone-1",
      name: "First zone",
      center_latitude: 12.9716,
      center_longitude: 77.5946,
      geometry: { type: "Polygon", coordinates: [[[77.5, 12.9], [77.7, 12.9], [77.7, 13.1], [77.5, 12.9]]] },
    },
    {
      id: "zone-2",
      name: "Second zone",
      centroid: { type: "Point", coordinates: [77.8, 13.2] },
      geometry: { type: "MultiPolygon", coordinates: [[[[77.75, 13.1], [77.9, 13.1], [77.9, 13.3], [77.75, 13.1]]]] },
    },
  ];

  it("converts every polygon and keeps its stable ID and center", () => {
    const collection = zoneFeatureCollection(zones);
    expect(collection.features).toHaveLength(2);
    expect(collection.features[0]).toMatchObject({ id: "zone-1", properties: { centerLatitude: 12.9716, centerLongitude: 77.5946 } });
    expect(zoneCenterCoordinates(zones[1])).toEqual([77.8, 13.2]);
  });

  it("calculates bounds across Polygon and MultiPolygon coordinates", () => {
    expect(featureCollectionBounds(zoneFeatureCollection(zones))).toEqual([[77.5, 12.9], [77.9, 13.3]]);
  });

  it("formats the popup as latitude, longitude", () => {
    expect(formatCenterCoordinates({ centerLatitude: 12.9716, centerLongitude: 77.5946 })).toBe("12.971600, 77.594600");
    expect(formatCenterCoordinates({ centerLatitude: null, centerLongitude: null })).toBe("Coordinates unavailable");
  });
});
