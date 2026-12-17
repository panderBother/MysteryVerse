import { createBrowserRouter, RouterProvider } from "react-router-dom";

import { AuthGate } from "../features/auth/AuthGate";
import { AuthPage } from "../pages/auth/AuthPage";
import { CreateRoomPage } from "../pages/rooms/CreateRoomPage";
import { GamePage } from "../pages/game/GamePage";
import { HistoryDetailPage } from "../pages/history/HistoryDetailPage";
import { HistoryPage } from "../pages/history/HistoryPage";
import { InvitePage } from "../pages/invite/InvitePage";
import { NotFoundPage } from "../pages/not-found/NotFoundPage";
import { LobbyPage } from "../pages/lobby/LobbyPage";
import { RoomPage } from "../pages/room/RoomPage";
import { ScriptDetailPage } from "../pages/script/ScriptDetailPage";

const router = createBrowserRouter([
  {
    path: "/login",
    element: <AuthPage />,
  },
  {
    path: "/invite/:token",
    element: <InvitePage />,
  },
  {
    element: <AuthGate />,
    children: [
      {
        path: "/",
        element: <LobbyPage />,
      },
      {
        path: "/scripts/:scriptId",
        element: <ScriptDetailPage />,
      },
      {
        path: "/rooms/create",
        element: <CreateRoomPage />,
      },
      {
        path: "/rooms/:roomId",
        element: <RoomPage />,
      },
      {
        path: "/games/:gameId",
        element: <GamePage />,
      },
      {
        path: "/me/history",
        element: <HistoryPage />,
      },
      {
        path: "/me/history/:gameId",
        element: <HistoryDetailPage />,
      },
    ],
  },
  {
    path: "*",
    element: <NotFoundPage />,
  },
]);

export function AppRouter(): React.JSX.Element {
  return <RouterProvider router={router} />;
}
