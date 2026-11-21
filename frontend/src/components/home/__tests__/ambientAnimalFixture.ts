import animalData from '../ambientAnimalClouds.json'
import { loadAmbientAnimalSource } from '../ambientAnimalSource'

export function loadAmbientAnimalFixture() {
  return loadAmbientAnimalSource(async () => animalData)
}
