import { apiTarget } from "../apiTarget";

describe("geliştirme vekilinin hedefi", () => {
  it.each([
    ["ayar yok", undefined, "http://localhost:8080"],
    ["ayar boş", "", "http://localhost:8080"],
    ["ikinci yer", "8081", "http://localhost:8081"],
  ])("%s", (_name, port, want) => {
    expect(apiTarget(port)).toBe(want);
  });
});
