resource "valgrid_agent" "dc1" {
  namespace_id = valgrid_namespace.production.id
  name         = "dc1-bind"
}

# Hand the credential to the agent, for example as a Kubernetes secret.
resource "kubernetes_secret" "valgrid_agent" {
  metadata {
    name      = "valgrid-agent"
    namespace = "dns"
  }
  data = {
    token = valgrid_agent.dc1.credential
  }
}
