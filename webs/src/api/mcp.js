import request from './request';

const root = '/v1/mcp';

export const getMCPSettings = () => request.get(`${root}/settings`);
export const saveMCPSettings = (data) => request.put(`${root}/settings`, data);
export const listMCPKeys = () => request.get(`${root}/keys`);
export const createMCPKey = (data) => request.post(`${root}/keys`, data);
export const revokeMCPKey = (id) => request.delete(`${root}/keys/${encodeURIComponent(id)}`);
export const deleteMCPKeyRecord = (id) => request.delete(`${root}/keys/${encodeURIComponent(id)}/record`);
export const listMCPClients = () => request.get(`${root}/oauth-clients`);
export const createMCPClient = (data) => request.post(`${root}/oauth-clients`, data);
export const revokeMCPClient = (id) => request.delete(`${root}/oauth-clients/${encodeURIComponent(id)}`);
export const deleteMCPClientRecord = (id) => request.delete(`${root}/oauth-clients/${encodeURIComponent(id)}/record`);
export const listMCPGrants = () => request.get(`${root}/grants`);
export const revokeMCPGrant = (id) => request.delete(`${root}/grants/${encodeURIComponent(id)}`);
export const deleteMCPGrantRecord = (id) => request.delete(`${root}/grants/${encodeURIComponent(id)}/record`);
export const getMCPConsent = (id) => request.get(`${root}/consents/${encodeURIComponent(id)}`);
export const decideMCPConsent = (id, data) => request.post(`${root}/consents/${encodeURIComponent(id)}`, data);
