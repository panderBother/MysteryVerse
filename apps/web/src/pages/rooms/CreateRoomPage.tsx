import { useSessionQuery } from "../../features/auth/api";
import { CreateRoomPanel } from "../../features/room/CreateRoomPanel";

export function CreateRoomPage(): React.JSX.Element {
  const session = useSessionQuery();

  return (
    <main className="mx-auto max-w-7xl px-4 py-8 sm:px-6 lg:py-10">
      <p className="font-mono text-caption text-action">CREATE ROOM</p>
      <h1 className="mt-3 font-narrative text-[clamp(1.8rem,4vw,3rem)] leading-tight">
        选择剧本，创建等待房。
      </h1>
      <p className="mt-3 max-w-2xl text-body leading-7 text-content-secondary">
        房间创建成功后会进入等待房。邀请加入、准备状态和开局条件由服务端权威校验。
      </p>
      <CreateRoomPanel nickname={session.data?.profile.nickname} showHeading />
    </main>
  );
}
