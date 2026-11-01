import { apiClient } from '../client'
export interface OfficialSource {provider:string;url:string}
export interface OfficialSnapshot{id:number;provider:string;source_url:string;source_sha256:string;status:string;checked_at:string}
export interface ReferencePrice{model:string;provider:string;input_per_mtok:number;output_per_mtok:number;cache_read_per_mtok:number;cache_write_per_mtok:number;status:string}
export interface OfficialDashboard {sources:OfficialSource[];snapshots:OfficialSnapshot[];reference_prices:ReferencePrice[];billing_auto_modified:boolean}
export const officialPricingAPI={
 list:()=>apiClient.get<{data:OfficialDashboard}>('/api/v1/admin/official-pricing'),
 refresh:(provider:string)=>apiClient.post('/api/v1/admin/official-pricing/refresh',{},{params:{provider},timeout:150000}),
 azureMeters:()=>apiClient.get('/api/v1/admin/official-pricing/azure-meters'),
 azureChanges:()=>apiClient.get('/api/v1/admin/official-pricing/azure-changes'),
 history:(provider?:string)=>apiClient.get<{data:{items:OfficialSnapshot[]}}>('/api/v1/admin/official-pricing/history',{params:{provider}})
}
export default officialPricingAPI
