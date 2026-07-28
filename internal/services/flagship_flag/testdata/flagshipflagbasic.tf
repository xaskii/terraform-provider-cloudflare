resource "cloudflare_flagship_app" "test" {
  account_id = "%[1]s"
  name       = "%[2]s"
}

resource "cloudflare_flagship_flag" "test" {
  account_id        = "%[1]s"
  app_id            = cloudflare_flagship_app.test.id
  key               = "%[3]s"
  default_variation = "off"
  enabled           = %[5]t
  variations = {
    off = "off"
    on  = "on"
  }
  rules       = []
  description = "%[4]s"
  type        = "string"
}
