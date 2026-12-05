import request from './request';

export const getRuleProviders = () => request.get('/v1/rule-providers/list');
export const getRuleProvider = (id) => request.get(`/v1/rule-providers/${id}`);
export const addRuleProvider = (data) =>
  request.post('/v1/rule-providers/add', data, data instanceof FormData ? { headers: { 'Content-Type': undefined } } : {});
export const updateRuleProvider = (data) =>
  request.post('/v1/rule-providers/update', data, data instanceof FormData ? { headers: { 'Content-Type': undefined } } : {});
export const deleteRuleProvider = (id) => request.delete('/v1/rule-providers/delete', { params: { id } });
export const refreshRuleProvider = (id) => request.post(`/v1/rule-providers/${id}/refresh`);
// 批量抓取逐条返回结果，不用单次请求的 30 秒超时截断整批操作。
export const refreshAllRuleProviders = () => request.post('/v1/rule-providers/refresh-all', {}, { timeout: 0 });

export const getRuleProviderProxy = () => request.get('/v1/rule-providers/proxy');
export const saveRuleProviderProxy = (server) => request.put('/v1/rule-providers/proxy', { server });
export const testRuleProviderProxy = () => request.post('/v1/rule-providers/proxy/test');
