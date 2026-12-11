import * as api from "./base";

export interface UpstreamServer {
	address: string;
	port: number;
	maxFails: number;
	failTimeout: number;
	backup: boolean;
}

export interface UpstreamServiceInput {
	name: string;
	scheme: "http" | "https";
	zoneKb: number;
	connectTimeout: number;
	retryOn: string[];
	servers: UpstreamServer[];
}

export interface UpstreamService extends UpstreamServiceInput {
	id: string;
}

const url = "/nginx/upstream-services";

export const upstreamServicesKey = ["upstream-services"];

export const getUpstreamServices = (): Promise<UpstreamService[]> => api.get({ url });

export const saveUpstreamService = (data: UpstreamServiceInput, id?: string): Promise<UpstreamService> =>
	id ? api.put({ url: `${url}/${id}`, data }) : api.post({ url, data });

export const deleteUpstreamService = (id: string): Promise<boolean> => api.del({ url: `${url}/${id}` });
