import type {
  InvitationCreateResponse,
  InvitationResolveRequest,
  InvitationResolveResponse,
  InvitationRevokeResponse,
} from "../../generated/contracts";
import { http } from "../../api/http";

export function createRoomInvitation(
  roomID: string,
  input: { max_uses?: number; expires_in_seconds?: number; invitee_user_ids?: string[] } = {},
): Promise<InvitationCreateResponse> {
  return http.post<InvitationCreateResponse>(`/rooms/${roomID}/invitations`, input);
}

export function resolveInvitation(
  input: InvitationResolveRequest,
): Promise<InvitationResolveResponse> {
  return http.post<InvitationResolveResponse>("/invitations/resolve", input);
}

export function revokeRoomInvitations(roomID: string): Promise<InvitationRevokeResponse> {
  return http.post<InvitationRevokeResponse>(`/rooms/${roomID}/invitations/revoke`, {});
}
