/**
 * Maps of the City of Lausanne (GLD-069), adapted from the City's carte_mn95
 * application (ol-lausanne-map-mn95.js, OlMapLausanne.js): the City's WMTS
 * base layers read from their capabilities (fetched once per page load) and the
 * extent the tiles cover. The default map source (utils/mapSources.ts, GLD-080);
 * components/thing/ThingMap.vue adds the object on top.
 */
import type { BaseLayerChoice, MapSource } from '@/utils/mapSources'
import type { SwissExtent } from '@/utils/swissProjection'
import OlFormatWMTSCapabilities from 'ol/format/WMTSCapabilities'
import OlLayerTile from 'ol/layer/Tile'
import OlSourceWMTS, { optionsFromCapabilities } from 'ol/source/WMTS'
// Registers EPSG:2056, which optionsFromCapabilities looks up by its code.
import '@/utils/swissProjection'

/** The City's WMTS capabilities (LV95 tiles); its origin is allowed by the server's CSP. */
export const LAUSANNE_WMTS_CAPABILITIES = 'https://tilesmn95.lausanne.ch/tiles/1.0.0/LausanneWMTS.xml'

/** The extent the City's tiles cover, in LV95 metres. */
export const LAUSANNE_EXTENT: SwissExtent = [2_532_500, 1_149_000, 2_545_625, 1_161_000]

/** The City's map application, opened on a box (the legacy iframe page). */
export const LAUSANNE_MAP_APP = 'https://golux.lausanne.ch/carte_mn95/'

/** The credit of every layer of the City. */
const LAUSANNE_ATTRIBUTION = '© Ville de Lausanne'

/** The City's base layers, the first one shown by default. */
export const LAUSANNE_LAYERS: BaseLayerChoice[] = [
  { id: 'fonds_geo_osm_bdcad_couleur', labelKey: 'planVille', attribution: LAUSANNE_ATTRIBUTION },
  { id: 'fonds_geo_osm_bdcad_gris', labelKey: 'cadastral', attribution: LAUSANNE_ATTRIBUTION },
  { id: 'orthophotos_ortho_lidar_2024', labelKey: 'ortho2024', attribution: LAUSANNE_ATTRIBUTION },
  { id: 'orthophotos_ortho_lidar_2016', labelKey: 'ortho2016', attribution: LAUSANNE_ATTRIBUTION },
]

/** Parsed WMTS capabilities, as optionsFromCapabilities takes them. */
type Capabilities = Parameters<typeof optionsFromCapabilities>[0]

let capabilities: Promise<Capabilities> | undefined

/** The parsed capabilities of the City's WMTS, fetched once (a failure is retried next time). */
function lausanneCapabilities (): Promise<Capabilities> {
  capabilities ??= fetch(LAUSANNE_WMTS_CAPABILITIES)
    .then(async res => {
      if (!res.ok) {
        throw new Error(`WMTS capabilities: HTTP ${res.status}`)
      }
      return new OlFormatWMTSCapabilities().read(await res.text())
    })
    .catch(error => {
      capabilities = undefined
      throw error
    })
  return capabilities
}

/** The City's base layers as tile layers, the default one visible; each knows its id. */
async function lausanneBaseLayers (): Promise<OlLayerTile<OlSourceWMTS>[]> {
  const parsed = await lausanneCapabilities()
  const layers: OlLayerTile<OlSourceWMTS>[] = []
  for (const [i, choice] of LAUSANNE_LAYERS.entries()) {
    const options = optionsFromCapabilities(parsed, {
      layer: choice.id, matrixSet: 'EPSG2056', format: 'image/png', style: 'default', crossOrigin: 'anonymous',
    })
    if (!options) {
      continue
    } // a layer the City no longer publishes
    const layer = new OlLayerTile({ source: new OlSourceWMTS(options), visible: i === 0 })
    layer.set('baseLayerId', choice.id)
    layers.push(layer)
  }
  return layers
}

/** The City's map application centred on a box, a margin around it. */
export function lausanneMapAppUrl (extent: number[], baseLayer = LAUSANNE_LAYERS[0]!.id): string {
  const margin = 20
  const params = new URLSearchParams({
    baselayer: baseLayer,
    lvisibles: '41',
    infodisplay: 'true',
    bb: 'true',
    minx: String(Math.round(extent[0]! - margin)),
    miny: String(Math.round(extent[1]! - margin)),
    maxx: String(Math.round(extent[2]! + margin)),
    maxy: String(Math.round(extent[3]! + margin)),
  })
  return `${LAUSANNE_MAP_APP}?${params.toString()}`
}

/** The City of Lausanne as a map source (GLD-080): its tiles cover the City only. */
export const lausanneMapSource: MapSource = {
  id: 'lausanne',
  extent: LAUSANNE_EXTENT,
  layers: LAUSANNE_LAYERS,
  baseLayers: lausanneBaseLayers,
  appUrl: lausanneMapAppUrl,
}
