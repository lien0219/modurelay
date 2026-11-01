package admin

import (
 "context"
 "crypto/sha256"
 "database/sql"
 "encoding/hex"
 "io"
 "net/http"
 "sort"
 "strings"
 "time"

 "github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
 "github.com/Wei-Shaw/sub2api/internal/pkg/response"
 "github.com/Wei-Shaw/sub2api/internal/service"
 "github.com/gin-gonic/gin"
)

// OfficialPricingHandler is an isolated, read-only, audit-ready official price
// monitoring service. It never mutates runtime billing or user selling prices.
type OfficialPricingHandler struct {
 db *sql.DB
 pricing *service.PricingService
 channels *service.ChannelService
 client *http.Client
}
func NewOfficialPricingHandler(db *sql.DB, pricing *service.PricingService, channels *service.ChannelService) *OfficialPricingHandler {
 return &OfficialPricingHandler{db:db,pricing:pricing,channels:channels,client:&http.Client{
  Timeout:15*time.Second,
  CheckRedirect:func(_ *http.Request,_ []*http.Request) error {return http.ErrUseLastResponse},
 }}
}
type officialPriceSource struct{ Provider string `json:"provider"`; URL string `json:"url"` }
var officialPriceSources = []officialPriceSource{
 {"openai","https://developers.openai.com/api/docs/pricing"},
 {"anthropic","https://platform.claude.com/docs/en/about-claude/pricing"},
 {"gemini","https://ai.google.dev/gemini-api/docs/pricing"},
 {"azure","https://prices.azure.com/api/retail/prices"},
 {"bedrock","https://aws.amazon.com/bedrock/pricing/"},
 {"xai","https://docs.x.ai/developers/pricing"},
 {"deepseek","https://api-docs.deepseek.com/quick_start/pricing"},
 {"mistral","https://mistral.ai/pricing/api/"},
 {"qwen","https://help.aliyun.com/zh/model-studio/models"},
 {"zhipu","https://open.bigmodel.cn/pricing"},
 {"moonshot","https://platform.moonshot.cn/docs/pricing"},
 {"minimax","https://platform.minimax.io/docs/guides/pricing"},
}
type officialSnapshot struct {
 ID int64 `json:"id"`
 Provider string `json:"provider"`
 SourceURL string `json:"source_url"`
 SourceSHA256 string `json:"source_sha256"`
 Status string `json:"status"`
 CheckedAt time.Time `json:"checked_at"`
}
type referencePrice struct {
 Model string `json:"model"`
 Provider string `json:"provider"`
 InputPerMTok float64 `json:"input_per_mtok"`
 OutputPerMTok float64 `json:"output_per_mtok"`
 CacheReadPerMTok float64 `json:"cache_read_per_mtok"`
 CacheWritePerMTok float64 `json:"cache_write_per_mtok"`
 Status string `json:"status"`
}
func (h *OfficialPricingHandler) List(c *gin.Context) {
 if h==nil || h.db==nil || h.pricing==nil {response.Error(c,503,"official pricing unavailable");return}
 ctx:=c.Request.Context()
 rows,err:=h.db.QueryContext(ctx,`SELECT DISTINCT ON (provider) id,provider,source_url,source_sha256,status,checked_at FROM official_pricing_snapshots ORDER BY provider,id DESC`)
 if err!=nil {response.Error(c,503,"official pricing snapshots unavailable");return}
 defer rows.Close()
 snapshots:=make([]officialSnapshot,0)
 for rows.Next(){var x officialSnapshot;if rows.Scan(&x.ID,&x.Provider,&x.SourceURL,&x.SourceSHA256,&x.Status,&x.CheckedAt)!=nil{response.Error(c,500,"failed to read official pricing snapshots");return};snapshots=append(snapshots,x)}
 if rows.Err()!=nil {response.Error(c,500,"failed to iterate official pricing snapshots");return}
 providers:=make([]officialPriceSource,len(officialPriceSources));copy(providers,officialPriceSources)
 reference:=make([]referencePrice,0)
 // LiteLLM+fallback values are explicitly NOT authenticated official pricing.
 for _, p:=range []struct{key,label string}{{"openai","openai"},{"anthropic","anthropic"},{"gemini","gemini"},{"vertex_ai","gemini"},{"xai","xai"},{"deepseek","deepseek"},{"mistral","mistral"},{"bedrock","bedrock"},{"azure","azure"},{"openrouter","other"}} {
  for _, name:=range h.pricing.ListModelNamesByProvider(p.key) {
   item:=h.pricing.GetIdentifiedModelPricing(name); if item==nil {continue}
   reference=append(reference,referencePrice{Model:name,Provider:p.label,InputPerMTok:item.InputCostPerToken*1e6,OutputPerMTok:item.OutputCostPerToken*1e6,CacheReadPerMTok:item.CacheReadInputTokenCost*1e6,CacheWritePerMTok:item.CacheCreationInputTokenCost*1e6,Status:"third_party_reference_unverified"})
  }
 }
 sort.Slice(reference,func(i,j int)bool{if reference[i].Provider==reference[j].Provider{return reference[i].Model<reference[j].Model};return reference[i].Provider<reference[j].Provider})
 channelPrices:=make([]gin.H,0)
 referenceDifferences:=make([]ChannelReferenceDifference,0)
 if h.channels!=nil {
  // A bounded listing: channel prices are configured base rates, NOT final group/user prices.
  for page:=1;page<=20;page++ {
   items,pageInfo,listErr:=h.channels.List(ctx,pagination.PaginationParams{Page:page,PageSize:100,SortBy:"created_at",SortOrder:"desc"},"","")
   if listErr!=nil {response.Error(c,503,"channel billing configuration lookup failed");return}
   for _,channel:=range items {
    referenceDifferences=append(referenceDifferences,compareChannelReference(channel,h.pricing)...)
    for _,entry:=range channel.ModelPricing {
     for _,model:=range entry.Models {
      channelPrices=append(channelPrices,gin.H{"channel_id":channel.ID,"channel_name":channel.Name,"channel_status":channel.Status,
       "platform":entry.Platform,"model":model,"billing_mode":entry.BillingMode,"input_price_per_token":entry.InputPrice,
       "output_price_per_token":entry.OutputPrice,"cache_write_price_per_token":entry.CacheWritePrice,
       "cache_read_price_per_token":entry.CacheReadPrice,"per_request_price":entry.PerRequestPrice,
       "intervals":entry.Intervals,"fast_multiplier":entry.FastMultiplier,"flex_multiplier":entry.FlexMultiplier,
       "note":"configured channel price only; final rate depends on group/user/context and other rules"})
     }
    }
   }
   if pageInfo==nil || page>=pageInfo.Pages {break}
  }
 }
 response.Success(c,gin.H{"sources":providers,"snapshots":snapshots,"reference_prices":reference,
  "channel_prices":channelPrices,"reference_differences":referenceDifferences,"billing_auto_modified":false,"channel_pricing_completeness":"bounded_to_2000_channels"})
}
func (h *OfficialPricingHandler) History(c *gin.Context) {
 if h==nil || h.db==nil {response.Error(c,503,"official pricing unavailable");return}
 provider:=strings.ToLower(strings.TrimSpace(c.Query("provider")))
 ctx:=c.Request.Context()
 var rows *sql.Rows;var err error
 if provider=="" {rows,err=h.db.QueryContext(ctx,`SELECT id,provider,source_url,source_sha256,status,checked_at FROM official_pricing_snapshots ORDER BY id DESC LIMIT 200`)} else {rows,err=h.db.QueryContext(ctx,`SELECT id,provider,source_url,source_sha256,status,checked_at FROM official_pricing_snapshots WHERE provider=$1 ORDER BY id DESC LIMIT 200`,provider)}
 if err!=nil{response.Error(c,503,"history unavailable");return};defer rows.Close()
 out:=make([]officialSnapshot,0)
 for rows.Next(){var x officialSnapshot;if rows.Scan(&x.ID,&x.Provider,&x.SourceURL,&x.SourceSHA256,&x.Status,&x.CheckedAt)!=nil{response.Error(c,500,"history read failed");return};out=append(out,x)}
 if rows.Err()!=nil{response.Error(c,500,"history read failed");return}
 response.Success(c,gin.H{"items":out})
}
func (h *OfficialPricingHandler) Refresh(c *gin.Context) {
 if h==nil||h.db==nil{response.Error(c,503,"official pricing unavailable");return}
 provider:=strings.ToLower(strings.TrimSpace(c.Query("provider")))
 selected:=make([]officialPriceSource,0)
 for _,source:=range officialPriceSources {if provider==""||provider=="all"||source.Provider==provider{selected=append(selected,source)}}
 if len(selected)==0 {response.BadRequest(c,"unsupported provider");return}
 ctx,cancel:=context.WithTimeout(c.Request.Context(),120*time.Second);defer cancel()
 out:=make([]gin.H,0,len(selected))
 for _,src:=range selected{
  if src.Provider=="azure" { status,digest,azureErr:=h.refreshAzure(ctx); if azureErr!=nil {out=append(out,gin.H{"provider":src.Provider,"status":"fetch_failed"});continue};out=append(out,gin.H{"provider":src.Provider,"status":status,"source_sha256":digest});continue }
  req,err:=http.NewRequestWithContext(ctx,http.MethodGet,src.URL,nil)
  if err!=nil{out=append(out,gin.H{"provider":src.Provider,"status":"failed"});continue}
  req.Header.Set("Accept","text/html,application/json")
  result,fetchErr:=h.client.Do(req)
  if fetchErr!=nil {out=append(out,gin.H{"provider":src.Provider,"status":"fetch_failed"});continue}
  // Bound payload and never follow redirects, use fixed domains, no user-supplied URL.
  body,readErr:=io.ReadAll(io.LimitReader(result.Body,2<<20))
  _=result.Body.Close()
  if readErr!=nil||result.StatusCode!=http.StatusOK||len(body)==0 {out=append(out,gin.H{"provider":src.Provider,"status":"fetch_failed","http_status":result.StatusCode});continue}
  hash:=sha256.Sum256(body)
  digest:=hex.EncodeToString(hash[:])
  // Page hashes are NOT prices. Human/provider-specific rule validation required.
  _,err=h.db.ExecContext(ctx,`INSERT INTO official_pricing_snapshots(provider,source_url,source_sha256,status,records) VALUES($1,$2,$3,'review_required','[]'::jsonb)`,src.Provider,src.URL,digest)
  if err!=nil{out=append(out,gin.H{"provider":src.Provider,"status":"persistence_failed"});continue}
  out=append(out,gin.H{"provider":src.Provider,"status":"review_required","source_sha256":digest})
 }
 response.Success(c,gin.H{"results":out,"note":"Source integrity refreshed; per-model official prices have NOT been automatically verified; billing unchanged"})
}
