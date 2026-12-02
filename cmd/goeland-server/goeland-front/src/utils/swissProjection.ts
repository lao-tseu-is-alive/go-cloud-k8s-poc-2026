/**
 * The Swiss LV95 projection (EPSG:2056) of the object maps, registered with
 * OpenLayers through proj4, and the extent tests shared by the map sources
 * (utils/mapSources.ts).
 */
import { register } from 'ol/proj/proj4'
import OlProjection from 'ol/proj/Projection'
import proj4 from 'proj4'

/** A box in LV95 metres: east min, north min, east max, north max. */
export type SwissExtent = [number, number, number, number]

/** The extent of swisstopo's LV95 tile grid, which holds the whole country. */
export const SWISS_GRID_EXTENT: SwissExtent = [2_420_000, 1_030_000, 2_900_000, 1_350_000]

proj4.defs('EPSG:2056', '+proj=somerc +lat_0=46.95240555555556 +lon_0=7.439583333333333 +k_0=1 +x_0=2600000 +y_0=1200000 +ellps=bessel +towgs84=674.374,15.056,405.346,0,0,0,0 +units=m +no_defs')
register(proj4)

/** The LV95 projection of the object maps. */
export const swissProjection = new OlProjection({ code: 'EPSG:2056', extent: SWISS_GRID_EXTENT, units: 'm' })

/** Whether a box (LV95) lies inside an extent. */
export function insideExtent (box: number[], extent: SwissExtent): boolean {
  const [minX, minY, maxX, maxY] = extent
  return box[0]! >= minX && box[1]! >= minY && box[2]! <= maxX && box[3]! <= maxY
}
