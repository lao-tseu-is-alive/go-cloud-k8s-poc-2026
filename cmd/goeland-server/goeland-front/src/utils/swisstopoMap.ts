/**
 * swisstopo's maps (GLD-080): the national maps, SWISSIMAGE and the
 * CadastralWebMap from wmts.geo.admin.ch, free open data shown with their
 * producers' credit. The tiles are addressed on swisstopo's fixed LV95 grid
 * (matrix set 2056_28: 29 levels from 4000 m to 0.1 m per pixel, 256-pixel
 * tiles, origin at the grid's top-left corner) instead of reading the 1.9 MB
 * capabilities, so the server's CSP only allows their images.
 */
import type { BaseLayerChoice, MapSource } from '@/utils/mapSources'
import OlLayerTile from 'ol/layer/Tile'
import OlSourceWMTS from 'ol/source/WMTS'
import OlTileGridWMTS from 'ol/tilegrid/WMTS'
import { MAP_GEO_ADMIN } from '@/utils/geometry'
import { SWISS_GRID_EXTENT, swissProjection } from '@/utils/swissProjection'

/** The origin of swisstopo's tiles; the server's CSP allows it as images only. */
export const SWISSTOPO_TILES = 'https://wmts.geo.admin.ch'

/** Metres per pixel of the levels of matrix set 2056_28 (the level is the index). */
export const SWISSTOPO_RESOLUTIONS = [
  4000, 3750, 3500, 3250, 3000, 2750, 2500, 2250, 2000, 1750, 1500, 1250, 1000, 750, 650, 500, 250, 100, 50, 20, 10, 5,
  2.5, 2, 1.5, 1, 0.5, 0.25, 0.1,
]

/** A swisstopo layer: its image format and its deepest level in the grid. */
interface SwisstopoLayer extends BaseLayerChoice {
  format: 'jpeg' | 'png'
  maxLevel: number
}

/** swisstopo's base layers, the first one shown by default (formats and levels from the capabilities). */
export const SWISSTOPO_LAYERS: SwisstopoLayer[] = [
  { id: 'ch.swisstopo.pixelkarte-farbe', labelKey: 'nationalMap', attribution: '© swisstopo', format: 'jpeg', maxLevel: 27 },
  { id: 'ch.swisstopo.pixelkarte-grau', labelKey: 'nationalMapGrey', attribution: '© swisstopo', format: 'jpeg', maxLevel: 27 },
  { id: 'ch.swisstopo.swissimage', labelKey: 'swissimage', attribution: '© CNES, Spot Image, swisstopo, NPOC', format: 'jpeg', maxLevel: 28 },
  { id: 'ch.kantone.cadastralwebmap-farbe', labelKey: 'cadastralWebMap', attribution: '© MO + cantons', format: 'png', maxLevel: 28 },
]

/** The REST template of a layer's tiles (OpenLayers fills {TileMatrix}, {TileCol}, {TileRow}). */
export function swisstopoTileTemplate (layer: SwisstopoLayer): string {
  return `${SWISSTOPO_TILES}/1.0.0/${layer.id}/default/current/2056/{TileMatrix}/{TileCol}/{TileRow}.${layer.format}`
}

/** swisstopo's base layers as tile layers, the default one visible. */
function swisstopoBaseLayers (): Promise<OlLayerTile<OlSourceWMTS>[]> {
  return Promise.resolve(SWISSTOPO_LAYERS.map((choice, i) => {
    const resolutions = SWISSTOPO_RESOLUTIONS.slice(0, choice.maxLevel + 1)
    const tileGrid = new OlTileGridWMTS({
      origin: [SWISS_GRID_EXTENT[0], SWISS_GRID_EXTENT[3]],
      resolutions,
      matrixIds: resolutions.map((_, level) => String(level)),
      extent: SWISS_GRID_EXTENT,
      tileSize: 256,
    })
    const source = new OlSourceWMTS({
      url: swisstopoTileTemplate(choice),
      requestEncoding: 'REST',
      layer: choice.id,
      matrixSet: '2056',
      style: 'default',
      format: `image/${choice.format}`,
      projection: swissProjection,
      tileGrid,
      crossOrigin: 'anonymous',
    })
    const layer = new OlLayerTile({ source, visible: i === 0 })
    layer.set('baseLayerId', choice.id)
    return layer
  }))
}

/** Metres per pixel of the zoom levels of map.geo.admin.ch's permalinks (the zoom is the index). */
const VIEWER_RESOLUTIONS = [650, 500, 250, 100, 50, 20, 10, 5, 2.5, 2, 1, 0.5, 0.25, 0.1]

/** The viewer's background layers; the CadastralWebMap is an overlay on the grey map. */
const VIEWER_BACKGROUNDS = new Set(['ch.swisstopo.pixelkarte-farbe', 'ch.swisstopo.pixelkarte-grau', 'ch.swisstopo.swissimage'])

/** The closest zoom of map.geo.admin.ch showing a box (with a margin) in about 800 pixels, at most 12. */
export function viewerZoom (extent: number[]): number {
  const span = Math.max(extent[2]! - extent[0]!, extent[3]! - extent[1]!) + 40
  let zoom = 0
  while (zoom < 12 && VIEWER_RESOLUTIONS[zoom + 1]! * 800 >= span) {
    zoom++
  }
  return zoom
}

/** map.geo.admin.ch centred on a box, with the chosen layer and a marker. */
export function swisstopoMapAppUrl (extent: number[], baseLayer = SWISSTOPO_LAYERS[0]!.id): string {
  const background = VIEWER_BACKGROUNDS.has(baseLayer) ? baseLayer : 'ch.swisstopo.pixelkarte-grau'
  const params = new URLSearchParams({
    E: String(Math.round((extent[0]! + extent[2]!) / 2)),
    N: String(Math.round((extent[1]! + extent[3]!) / 2)),
    zoom: String(viewerZoom(extent)),
    bgLayer: background,
    crosshair: 'marker',
  })
  if (background !== baseLayer) {
    params.set('layers', baseLayer)
  }
  return `${MAP_GEO_ADMIN}?${params.toString()}`
}

/** swisstopo as a map source (GLD-080): its tiles cover the whole country. */
export const swisstopoMapSource: MapSource = {
  id: 'swisstopo',
  extent: SWISS_GRID_EXTENT,
  layers: SWISSTOPO_LAYERS,
  baseLayers: swisstopoBaseLayers,
  appUrl: swisstopoMapAppUrl,
}
