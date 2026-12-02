import type { SwissExtent } from '@/utils/swissProjection'
/**
 * The base maps of the object pages (GLD-080), chosen per deployment by
 * GOELAND_MAP_SOURCE and announced by GET /config: the City of Lausanne's WMTS
 * (utils/lausanneMap.ts, the default) or swisstopo's (utils/swisstopoMap.ts).
 * The server's CSP allows the tiles of the configured source only, so the
 * component (components/thing/ThingMap.vue) never mixes them.
 */
import type OlLayerTile from 'ol/layer/Tile'
import type OlSourceWMTS from 'ol/source/WMTS'
import { lausanneMapSource } from '@/utils/lausanneMap'
import { swisstopoMapSource } from '@/utils/swisstopoMap'

/** Identifier of a map source, as GOELAND_MAP_SOURCE names it. */
export type MapSourceId = 'lausanne' | 'swisstopo'

/** A base layer offered on the map. */
export interface BaseLayerChoice {
  /** The WMTS layer identifier of its source. */
  id: string
  /** The i18n key of its name (thingPage.map.layers.*). */
  labelKey: string
  /** The credit its producer asks for, shown under the map. */
  attribution: string
}

/** A provider of base maps in LV95. */
export interface MapSource {
  id: MapSourceId
  /** The extent its tiles cover; outside, the page shows the outline preview. */
  extent: SwissExtent
  /** The base layers, the first one shown by default. */
  layers: BaseLayerChoice[]
  /** The base layers as tile layers, the default one visible; each knows its id (baseLayerId). */
  baseLayers: () => Promise<OlLayerTile<OlSourceWMTS>[]>
  /** The source's own map application opened on a box, with a base layer. */
  appUrl: (extent: number[], baseLayer: string) => string
}

const sources: Record<MapSourceId, MapSource> = { lausanne: lausanneMapSource, swisstopo: swisstopoMapSource }

/** The map source a deployment announces; Lausanne when unset or unknown (an older server). */
export function mapSourceFor (id?: string): MapSource {
  return id === 'swisstopo' ? sources.swisstopo : sources.lausanne
}
