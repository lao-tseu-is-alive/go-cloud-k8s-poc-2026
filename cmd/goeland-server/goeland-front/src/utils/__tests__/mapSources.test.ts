import { describe, expect, it } from 'vitest'
import { lausanneMapAppUrl, lausanneMapSource } from '../lausanneMap'
import { mapSourceFor } from '../mapSources'
import { insideExtent, SWISS_GRID_EXTENT } from '../swissProjection'
import { SWISSTOPO_LAYERS, SWISSTOPO_RESOLUTIONS, swisstopoMapAppUrl, swisstopoTileTemplate, viewerZoom } from '../swisstopoMap'

// A building of the Place de la Palud (Lausanne), in LV95 metres.
const PALUD: [number, number, number, number] = [2_538_050, 1_152_600, 2_538_090, 1_152_640]

describe('map sources (GLD-080)', () => {
  it('picks the announced source, Lausanne by default', () => {
    expect(mapSourceFor('swisstopo').id).toBe('swisstopo')
    expect(mapSourceFor('lausanne').id).toBe('lausanne')
    expect(mapSourceFor(undefined).id).toBe('lausanne')
    expect(mapSourceFor('osm').id).toBe('lausanne')
  })

  it('covers the City with Lausanne, the country with swisstopo', () => {
    const geneva = [2_500_000, 1_117_000, 2_500_050, 1_117_050]
    expect(insideExtent(PALUD, lausanneMapSource.extent)).toBe(true)
    expect(insideExtent(geneva, lausanneMapSource.extent)).toBe(false)
    expect(insideExtent(geneva, mapSourceFor('swisstopo').extent)).toBe(true)
    expect(insideExtent(geneva, SWISS_GRID_EXTENT)).toBe(true)
  })

  it('addresses swisstopo tiles on the 2056_28 grid', () => {
    expect(SWISSTOPO_RESOLUTIONS).toHaveLength(29)
    expect(SWISSTOPO_RESOLUTIONS.at(-1)).toBe(0.1)
    expect(swisstopoTileTemplate(SWISSTOPO_LAYERS[0]!)).toBe(
      'https://wmts.geo.admin.ch/1.0.0/ch.swisstopo.pixelkarte-farbe/default/current/2056/{TileMatrix}/{TileCol}/{TileRow}.jpeg')
    for (const layer of SWISSTOPO_LAYERS) {
      expect(layer.maxLevel).toBeLessThan(SWISSTOPO_RESOLUTIONS.length)
      expect(layer.attribution).toMatch(/^© /)
    }
  })

  it('opens map.geo.admin.ch on the object, the cadastre over the grey map', () => {
    const url = new URL(swisstopoMapAppUrl(PALUD))
    expect(url.origin).toBe('https://map.geo.admin.ch')
    expect(url.searchParams.get('E')).toBe('2538070')
    expect(url.searchParams.get('N')).toBe('1152620')
    expect(url.searchParams.get('bgLayer')).toBe('ch.swisstopo.pixelkarte-farbe')
    expect(url.searchParams.get('layers')).toBeNull()
    const cadastre = new URL(swisstopoMapAppUrl(PALUD, 'ch.kantone.cadastralwebmap-farbe'))
    expect(cadastre.searchParams.get('bgLayer')).toBe('ch.swisstopo.pixelkarte-grau')
    expect(cadastre.searchParams.get('layers')).toBe('ch.kantone.cadastralwebmap-farbe')
  })

  it('zooms the viewer to the size of the object', () => {
    expect(viewerZoom(PALUD)).toBe(12)
    expect(viewerZoom([2_538_000, 1_152_000, 2_538_400, 1_152_100])).toBe(10)
    expect(viewerZoom([2_530_000, 1_150_000, 2_545_000, 1_160_000])).toBe(5)
  })

  it('keeps the City map application link', () => {
    expect(lausanneMapAppUrl(PALUD)).toContain('minx=2538030&miny=1152580&maxx=2538110&maxy=1152660')
  })
})
