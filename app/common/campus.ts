export type Building = { code: string, area: string, name: string }
export type Campus = {
  code: string,
  name: string,
  buildings: Building[],
  latitude: number,
  longitude: number,
  radiusMeters: number
}
export type Profile = {
  nickname: string,
  avatar: string,
  bio: string,
  tags: string[],
  buildingCode: string,
  buildingName: string,
  buildingEnabled: boolean
}
