package config

import "encoding/json"

type TapperPluginConfig struct {
	Port                int                    `json:"Port"`
	Logging             bool                   `json:"Logging"`
	UpdateURL           string                 `json:"UpdateUrl"`
	ServiceID           string                 `json:"ServiceId"`
	IIKOServerAPILogin  string                 `json:"IIKOServerAPILogin"`
	IIKOServerAPIPass   string                 `json:"IIKOServerAPIPass"`
	IIKOServerAPIServer string                 `json:"IIKOServerAPIServer"`
	PayFormName         string                 `json:"PayFormName"`
	PrintCheck          bool                   `json:"PrintCheck"`
	CashierPin          string                 `json:"CashierPin"`
	UseOnOrderChanged   bool                   `json:"UseOnOrderChanged"`
	ErrorCode           int                    `json:"errorCode"`
	ErrorMessage        string                 `json:"errorMessage"`
	Raw                 map[string]interface{} `json:"-"`
}

func (c *TapperPluginConfig) UnmarshalJSON(data []byte) error {
	type plain TapperPluginConfig
	var decoded plain
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	var raw map[string]interface{}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	decoded.Raw = raw
	*c = TapperPluginConfig(decoded)
	return nil
}

func (c TapperPluginConfig) Masked() TapperPluginConfig {
	masked := c
	masked.Raw = cloneMap(c.Raw)
	masked.IIKOServerAPIPass = "***"
	masked.CashierPin = "***"
	if masked.Raw == nil {
		masked.Raw = make(map[string]interface{})
	}
	masked.Raw["IIKOServerAPIPass"] = "***"
	masked.Raw["CashierPin"] = "***"
	return masked
}

func cloneMap(source map[string]interface{}) map[string]interface{} {
	if source == nil {
		return nil
	}
	result := make(map[string]interface{}, len(source))
	for key, value := range source {
		result[key] = value
	}
	return result
}

func (c TapperPluginConfig) LoggingDisabled() bool { return !c.Logging }
