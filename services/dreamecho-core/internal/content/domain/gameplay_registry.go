package domain

const GameplayRegistryProtocol = "dreamecho.gameplay_components.v1"
const GameplayRegistryVersion = "1.0.0"

type GameplayComponentDescriptor struct {
	ComponentID             string   `json:"componentId"`
	Version                 string   `json:"version"`
	ImplementationHash      string   `json:"implementationHash"`
	ProviderKind            string   `json:"providerKind"`
	ConfigurationProjection string   `json:"configurationProjection"`
	RequiredCapabilities    []string `json:"requiredCapabilities"`
}
type GameplayTemplateDescriptor struct {
	TemplateID           string   `json:"templateId"`
	Version              string   `json:"version"`
	RequiredComponentIDs []string `json:"requiredComponentIds"`
	AllowedComponentIDs  []string `json:"allowedComponentIds"`
}
type GameplayExternalCodePolicy struct {
	Execution          string `json:"execution"`
	RemoteScripts      bool   `json:"remoteScripts"`
	PublicInstallation bool   `json:"publicInstallation"`
	Authority          string `json:"authority"`
}
type GameplayComponentCatalog struct {
	SchemaVersion      string                        `json:"schemaVersion"`
	Protocol           string                        `json:"protocol"`
	RegistryVersion    string                        `json:"registryVersion"`
	RegistryHash       string                        `json:"registryHash"`
	Components         []GameplayComponentDescriptor `json:"components"`
	Templates          []GameplayTemplateDescriptor  `json:"templates"`
	ExternalCodePolicy GameplayExternalCodePolicy    `json:"externalCodePolicy"`
}
type GameplayComponentReference struct {
	ComponentID        string `json:"componentId"`
	Version            string `json:"version"`
	ImplementationHash string `json:"implementationHash"`
	ConfigurationHash  string `json:"configurationHash"`
}
type GameplayComponentAssembly struct {
	SchemaVersion        string                       `json:"schemaVersion"`
	Protocol             string                       `json:"protocol"`
	RegistryVersion      string                       `json:"registryVersion"`
	RegistryHash         string                       `json:"registryHash"`
	TemplateID           string                       `json:"templateId"`
	TemplateVersion      string                       `json:"templateVersion"`
	Components           []GameplayComponentReference `json:"components"`
	RequiredCapabilities []string                     `json:"requiredCapabilities"`
}
