import axios, { AxiosInstance } from "axios";

export interface ApiResponse<T = any> {
  code: number;
  msg: string;
  data: T;
}

const instance: AxiosInstance = axios.create({
  baseURL: "/api",
  timeout: 80000,
  withCredentials: true,
});

instance.interceptors.response.use(
  (response) => {
    return response.data;
  },
  async (error) => {
    const { message } = await import("antd");

    if (error.response?.status === 401) {
      message.error(error.response.data?.msg || "请先登录");
      const isManagePage = window.location.pathname.startsWith("/manage");
      if (error.response.data?.data?.private_access && !isManagePage) {
        // 前台私有化拦截（如观看密码已被修改）：回到输入观看密码页
        const current = window.location.pathname + window.location.search;
        window.location.href = `/unlock?redirect=${encodeURIComponent(current)}`;
      } else {
        window.location.href = "/login";
      }
    } else if (error.response?.status === 403) {
      message.error(error.response.data?.msg || "无访问权限");
    } else if (error.response?.status === 429) {
      message.error(error.response.data?.msg || "操作过于频繁，请稍后再试");
    } else {
      message.error("服务器繁忙，请稍后再试");
    }

    return Promise.reject(error);
  },
);

export const ApiGet = <T = any>(
  url: string,
  params?: Record<string, any>,
): Promise<ApiResponse<T>> => {
  return instance.get(url, { params }) as any;
};

export const ApiPost = <T = any>(
  url: string,
  data?: any,
): Promise<ApiResponse<T>> => {
  return instance.post(url, data) as any;
};

/** 长耗时请求（如批量站点连通性检测），可单独指定超时时间（ms）。 */
export const ApiPostLong = <T = any>(
  url: string,
  data?: any,
  timeout = 300000,
): Promise<ApiResponse<T>> => {
  return instance.post(url, data, { timeout }) as any;
};

export default instance;
