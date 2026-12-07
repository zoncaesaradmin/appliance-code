package meta

type WebhookPayload struct {
	Object string  `json:"object"`
	Entry  []Entry `json:"entry"`
}
type Entry struct {
	Changes []Change `json:"changes"`
}
type Change struct {
	Value Value `json:"value"`
}
type Value struct {
	Messages []Message `json:"messages"`
	Statuses []Status  `json:"statuses"`
	Metadata Metadata  `json:"metadata"`
}
type Metadata struct {
	DisplayPhoneNumber string `json:"display_phone_number,omitempty"`
	PhoneNumberID      string `json:"phone_number_id,omitempty"`
}
type Message struct {
	ID          string       `json:"id,omitempty"`
	From        string       `json:"from"`
	Type        string       `json:"type"`
	Text        *Text        `json:"text,omitempty"`
	Location    *Location    `json:"location,omitempty"`
	Interactive *Interactive `json:"interactive,omitempty"`
	Button      *ButtonReply `json:"button,omitempty"`
}

// Status is a provider acknowledgement/update. Statuses are separate from
// inbound messages so they cannot trigger a customer reply.
type Status struct {
	ID          string        `json:"id,omitempty"`
	Status      string        `json:"status,omitempty"`
	Timestamp   string        `json:"timestamp,omitempty"`
	RecipientID string        `json:"recipient_id,omitempty"`
	Errors      []StatusError `json:"errors,omitempty"`
}
type StatusError struct {
	Code    int    `json:"code,omitempty"`
	Title   string `json:"title,omitempty"`
	Message string `json:"message,omitempty"`
}
type Text struct {
	Body string `json:"body"`
}
type Location struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Name      string  `json:"name,omitempty"`
}
type Interactive struct {
	Type        string       `json:"type"`
	ButtonReply *ButtonReply `json:"button_reply,omitempty"`
	ListReply   *ListReply   `json:"list_reply,omitempty"`
}
type ButtonReply struct {
	ID      string `json:"id,omitempty"`
	Title   string `json:"title,omitempty"`
	Payload string `json:"payload,omitempty"`
	Text    string `json:"text,omitempty"`
}
type ListReply struct {
	ID          string `json:"id"`
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
}
type SendTextRequest struct {
	MessagingProduct string   `json:"messaging_product"`
	RecipientType    string   `json:"recipient_type"`
	To               string   `json:"to"`
	Type             string   `json:"type"`
	Text             SendText `json:"text"`
}
type SendText struct {
	PreviewURL bool   `json:"preview_url"`
	Body       string `json:"body"`
}
type SendInteractiveRequest struct {
	MessagingProduct string             `json:"messaging_product"`
	RecipientType    string             `json:"recipient_type"`
	To               string             `json:"to"`
	Type             string             `json:"type"`
	Interactive      InteractivePayload `json:"interactive"`
}
type InteractivePayload struct {
	Type   string            `json:"type"`
	Body   InteractiveBody   `json:"body"`
	Action InteractiveAction `json:"action"`
}
type InteractiveBody struct {
	Type string `json:"type"`
	Text string `json:"text"`
}
type InteractiveAction struct {
	Name     string               `json:"name,omitempty"`
	Button   string               `json:"button,omitempty"`
	Buttons  []InteractiveButton  `json:"buttons,omitempty"`
	Sections []InteractiveSection `json:"sections,omitempty"`
}
type InteractiveButton struct {
	Type  string           `json:"type"`
	Reply InteractiveReply `json:"reply"`
}
type InteractiveReply struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}
type InteractiveSection struct {
	Title string           `json:"title,omitempty"`
	Rows  []InteractiveRow `json:"rows"`
}
type InteractiveRow struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
}
type SendTemplateRequest struct {
	MessagingProduct string      `json:"messaging_product"`
	RecipientType    string      `json:"recipient_type"`
	To               string      `json:"to"`
	Type             string      `json:"type"`
	Template         OTPTemplate `json:"template"`
}
type OTPTemplate struct {
	Name       string              `json:"name"`
	Language   TemplateLanguage    `json:"language"`
	Components []TemplateComponent `json:"components,omitempty"`
}
type TemplateLanguage struct {
	Code string `json:"code"`
}
type TemplateComponent struct {
	Type       string              `json:"type"`
	SubType    string              `json:"sub_type,omitempty"`
	Index      string              `json:"index,omitempty"`
	Parameters []TemplateParameter `json:"parameters,omitempty"`
}
type TemplateParameter struct {
	Type    string `json:"type"`
	Text    string `json:"text,omitempty"`
	Payload string `json:"payload,omitempty"`
}
type SendMessageResponse struct {
	MessagingProduct string           `json:"messaging_product,omitempty"`
	Contacts         []MessageContact `json:"contacts,omitempty"`
	Messages         []SentMessage    `json:"messages"`
}
type MessageContact struct {
	Input string `json:"input,omitempty"`
	WaID  string `json:"wa_id,omitempty"`
}
type SentMessage struct {
	ID            string `json:"id"`
	MessageStatus string `json:"message_status,omitempty"`
}
