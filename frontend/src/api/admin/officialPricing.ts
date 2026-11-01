import { apiClient } from '../client'
export interface OfficialSource {provider:string;url:string}
export interface OfficialSnapshot{id:number;provider:string;source_url:string;source_sha256:string;status:string;checked_at:string}
export interface ReferencePrice{model:string;provider:string;input_per_mtok:number;output_per_mtok:number;cache_read_per_mtok:number;cache_write_per_mtok:number;status:string}
export interface ConfiguredChannelRate {channel_id:number;channel_name:string;channel_status:string;platform:string;model:string;billing_mode:string;input_price_per_token:number|null;output_price_per_token:number|null;cache_write_price_per_token:number|null;cache_read_price_per_token:number|null;per_request_price:number|null;note:string}
export interface ReferenceDifference {channel_id:number;channel_name:string;model:string;platform:string;metric:string;channel_per_token:string;reference_per_token:string;difference_per_token:string;classification:string}
export interface OfficialDashboard {sources:OfficialSource[];snapshots:OfficialSnapshot[];reference_prices:ReferencePrice[];channel_prices:ConfiguredChannelRate[];reference_differences:ReferenceDifference[];billing_auto_modified:boolean}
export interface ReviewedQuoteInput {provider:string;model:string;metric:string;unit:string;currency:string;amount_decimal:string;region:string;service_tier:string;context_min:number;context_max:number;effective_at:string;source_snapshot_id:number;review_note:string}
export interface ReviewedQuote extends ReviewedQuoteInput{id:number;source_url:string;source_sha256:string;attestation:string;created_at:string}
export interface ReviewedQuoteChange{key:string;provider:string;model:string;metric:string;before:string;after:string;kind:string;attestation:string}
export const officialPricingAPI={
 state:()=>apiClient.get('/api/v1/admin/official-pricing/state'),
 setState:(enabled:boolean)=>apiClient.put('/api/v1/admin/official-pricing/state',{enabled}),
 list:()=>apiClient.get<{data:OfficialDashboard}>('/api/v1/admin/official-pricing'),
 refresh:(provider:string)=>apiClient.post('/api/v1/admin/official-pricing/refresh',{},{params:{provider},timeout:150000}),
 azureMeters:()=>apiClient.get('/api/v1/admin/official-pricing/azure-meters'),
 azureChanges:()=>apiClient.get('/api/v1/admin/official-pricing/azure-changes'),
 sourceChanges:()=>apiClient.get('/api/v1/admin/official-pricing/source-changes'),
 quotes:()=>apiClient.get('/api/v1/admin/official-pricing/quotes'),
 quoteChanges:()=>apiClient.get('/api/v1/admin/official-pricing/quotes/changes'),
 reviewedReconciliation:()=>apiClient.get('/api/v1/admin/official-pricing/reconciliation/reviewed'),
 reviewQuote:(payload:ReviewedQuoteInput)=>apiClient.post('/api/v1/admin/official-pricing/quotes/review',payload),
 syncXAI:(api_key:string)=>apiClient.post('/api/v1/admin/official-pricing/xai/sync',{api_key},{timeout:45000}),
 discoverModels:(provider:string,api_key:string)=>apiClient.post('/api/v1/admin/official-pricing/models/discover',{provider,api_key},{timeout:90000}),
 history:(provider?:string)=>apiClient.get<{data:{items:OfficialSnapshot[]}}>('/api/v1/admin/official-pricing/history',{params:{provider}})
}
export default officialPricingAPI
