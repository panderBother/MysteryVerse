import { useQuery } from "@tanstack/react-query";

import type {
  AuthLoginRequest,
  AuthRegisterRequest,
  AuthSessionResponse,
  CurrentUserResponse,
} from "../../generated/contracts";
import { http } from "../../api/http";
import { AppError } from "../../lib/errors";

export const SESSION_QUERY_KEY = ["auth", "session"] as const;

export function login(input: AuthLoginRequest): Promise<AuthSessionResponse> {
  return http.post<AuthSessionResponse>("/auth/login", input);
}

export function register(input: AuthRegisterRequest): Promise<AuthSessionResponse> {
  return http.post<AuthSessionResponse>("/auth/register", input);
}

export function getCurrentUser(): Promise<CurrentUserResponse> {
  return http.get<CurrentUserResponse>("/me");
}

export function logout(): Promise<{ revoked_session_count: number }> {
  return http.post<{ revoked_session_count: number }>("/auth/logout", {
    all_devices: false,
  });
}

export function useSessionQuery() {
  return useQuery({
    queryKey: SESSION_QUERY_KEY,
    queryFn: getCurrentUser,
    retry: false,
    staleTime: 30_000,
  });
}

export function isAuthenticationRequired(error: unknown): boolean {
  return error instanceof AppError && error.code === "AUTH_REQUIRED";
}
