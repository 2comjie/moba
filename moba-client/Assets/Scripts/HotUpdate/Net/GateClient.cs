using System;
using System.Buffers;
using System.Collections.Concurrent;
using System.IO;
using System.Net.Sockets;
using System.Threading;
using Cysharp.Threading.Tasks;
using Google.Protobuf;
using Moba.Pb.Client;
using Moba.Pb.Packet;
using UnityEngine;

namespace Moba.HotUpdate.Net
{
    public sealed class GateClient : IDisposable
    {
        private const int LenFieldBytes = 4;
        private const int TypeFieldBytes = 1;
        private const int FrameHeadBytes = LenFieldBytes + TypeFieldBytes;
        private const int MaxPacketBytes = 2 * 1024 * 1024;
        private const int RequestTimeoutMs = 8000;

        private readonly int _pingIntervalSec;
        private readonly SemaphoreSlim _writeLock = new(1, 1);
        private readonly ConcurrentDictionary<uint, UniTaskCompletionSource<Rsp>> _pendingReqs = new();
        private readonly ConcurrentDictionary<uint, long> _pendingPings = new();

        private TcpClient _tcp;
        private NetworkStream _stream;
        private CancellationTokenSource _connCts;
        private int _seqCounter;
        private int _closeFlag;
        private bool _kicked;
        private bool _manualClose;

        public bool IsConnected => _tcp is { Connected: true } && _connCts is { IsCancellationRequested: false };
        public long LastRttMs { get; private set; }
        public string ConnectedEndpoint { get; private set; } = string.Empty;

        public event Action<KickReason, string> OnKicked;
        public event Action<Push> OnPush;
        public event Action<long> OnPong;
        public event Action<string> OnDisconnected;

        public GateClient(int pingIntervalSec = 10)
        {
            _pingIntervalSec = Math.Max(pingIntervalSec, 3);
        }

        public async UniTask ConnectAndBindAsync(string host, int port, string ticket, CancellationToken ct = default)
        {
            Disconnect();

            var tcp = new TcpClient { NoDelay = true };
            var connCts = new CancellationTokenSource();
            using var linkedCts = CancellationTokenSource.CreateLinkedTokenSource(ct, connCts.Token);
            using var connectTimeout = new CancellationTokenSource(RequestTimeoutMs);
            using var dialCts = CancellationTokenSource.CreateLinkedTokenSource(linkedCts.Token, connectTimeout.Token);
            using var closeOnCancel = dialCts.Token.Register(() => tcp.Close());

            try
            {
                await tcp.ConnectAsync(host, port);
            }
            catch (Exception ex)
            {
                tcp.Dispose();
                connCts.Dispose();
                throw new Exception($"连接 Gate 失败 addr {host}:{port} err {ex.Message}", ex);
            }

            _tcp = tcp;
            _stream = tcp.GetStream();
            _connCts = connCts;
            _closeFlag = 0;
            _kicked = false;
            _manualClose = false;
            ConnectedEndpoint = $"{host}:{port}";

            // 先启动读循环 再发 BindReq 才能收到 BindRsp
            ReadLoopAsync(_stream, connCts.Token).Forget();

            try
            {
                var rsp = await SendRequestAsync(RouterId.Bind, new BindReq { Ticket = ticket }, linkedCts.Token);
                if (rsp.Code != 0)
                {
                    throw new ApiException(rsp.Code, rsp.Msg);
                }
            }
            catch
            {
                Disconnect();
                throw;
            }

            Debug.Log($"[GateClient] 绑定成功 addr {ConnectedEndpoint}");
            HeartbeatLoopAsync(connCts.Token).Forget();
        }

        public async UniTask<Rsp> SendRequestAsync(RouterId routerId, IMessage body, CancellationToken ct = default)
        {
            var seq = NextSeq();
            var req = new Req
            {
                Header = new Header { Seq = seq, RouterId = (uint)routerId },
                Body = body == null ? ByteString.Empty : body.ToByteString()
            };

            var tcs = new UniTaskCompletionSource<Rsp>();
            _pendingReqs[seq] = tcs;

            try
            {
                await WriteFrameAsync(PkType.Req, req, ct);
                using var timeoutCts = new CancellationTokenSource(RequestTimeoutMs);
                using var linked = CancellationTokenSource.CreateLinkedTokenSource(ct, timeoutCts.Token);
                using var reg = linked.Token.Register(() =>
                {
                    if (_pendingReqs.TryRemove(seq, out var pending))
                    {
                        pending.TrySetException(new TimeoutException($"Gate 请求超时 router {routerId} seq {seq}"));
                    }
                });
                return await tcs.Task;
            }
            catch
            {
                _pendingReqs.TryRemove(seq, out _);
                throw;
            }
        }

        public void Disconnect()
        {
            _manualClose = true;
            CloseInternal("manual_disconnect");
        }

        public void Dispose()
        {
            Disconnect();
            _writeLock.Dispose();
        }

        private async UniTaskVoid HeartbeatLoopAsync(CancellationToken ct)
        {
            try
            {
                while (!ct.IsCancellationRequested)
                {
                    await UniTask.Delay(TimeSpan.FromSeconds(_pingIntervalSec), DelayType.Realtime, cancellationToken: ct);
                    var seq = NextSeq();
                    var nowMs = DateTimeOffset.UtcNow.ToUnixTimeMilliseconds();
                    _pendingPings[seq] = nowMs;

                    await WriteFrameAsync(PkType.Ping, new Moba.Pb.Packet.Ping { Seq = seq, ClientTimeUnix = nowMs }, ct);
                }
            }
            catch (OperationCanceledException)
            {
            }
            catch (Exception ex)
            {
                Debug.LogWarning($"[GateClient] 心跳发送失败 err {ex.Message}");
                CloseInternal(ex.Message);
            }
        }

        private async UniTaskVoid ReadLoopAsync(NetworkStream stream, CancellationToken ct)
        {
            var lenBuf = new byte[LenFieldBytes];
            var disconnectReason = "remote_closed";
            try
            {
                while (!ct.IsCancellationRequested)
                {
                    if (!await ReadExactAsync(stream, lenBuf, 0, LenFieldBytes, ct))
                    {
                        break;
                    }

                    var payloadLen = ((uint)lenBuf[0] << 24) | ((uint)lenBuf[1] << 16) | ((uint)lenBuf[2] << 8) | lenBuf[3];
                    if (payloadLen < TypeFieldBytes || payloadLen > MaxPacketBytes)
                    {
                        disconnectReason = $"invalid_packet_len {payloadLen}";
                        break;
                    }

                    var payload = ArrayPool<byte>.Shared.Rent((int)payloadLen);
                    try
                    {
                        if (!await ReadExactAsync(stream, payload, 0, (int)payloadLen, ct))
                        {
                            break;
                        }
                        await DispatchFrameAsync((PkType)payload[0], payload, TypeFieldBytes, (int)payloadLen - TypeFieldBytes);
                    }
                    finally
                    {
                        ArrayPool<byte>.Shared.Return(payload);
                    }
                }
            }
            catch (OperationCanceledException)
            {
                return;
            }
            catch (Exception ex)
            {
                disconnectReason = ex.Message;
            }

            CloseInternal(disconnectReason);
        }

        private async UniTask DispatchFrameAsync(PkType pkType, byte[] buf, int offset, int count)
        {
            switch (pkType)
            {
                case PkType.Rsp:
                {
                    var rsp = ParseMessage(Rsp.Parser, buf, offset, count);
                    if (rsp.Header != null && _pendingReqs.TryRemove(rsp.Header.Seq, out var tcs))
                    {
                        tcs.TrySetResult(rsp);
                    }
                    break;
                }
                case PkType.Pong:
                {
                    var pong = ParseMessage(Pong.Parser, buf, offset, count);
                    if (_pendingPings.TryRemove(pong.Seq, out var sentMs))
                    {
                        LastRttMs = Math.Max(0, DateTimeOffset.UtcNow.ToUnixTimeMilliseconds() - sentMs);
                        await UniTask.SwitchToMainThread();
                        OnPong?.Invoke(LastRttMs);
                    }
                    break;
                }
                case PkType.Push:
                {
                    var push = ParseMessage(Push.Parser, buf, offset, count);
                    if (push.Header != null && (RouterId)push.Header.RouterId == RouterId.Kick)
                    {
                        var kick = KickPush.Parser.ParseFrom(push.Body);
                        _kicked = true;
                        Debug.LogWarning($"[GateClient] 收到踢下线通知 reason {kick.Reason} msg {kick.Msg}");
                        await UniTask.SwitchToMainThread();
                        OnKicked?.Invoke(kick.Reason, kick.Msg);
                        CloseInternal("kicked");
                        return;
                    }

                    await UniTask.SwitchToMainThread();
                    OnPush?.Invoke(push);
                    break;
                }
                default:
                    Debug.LogWarning($"[GateClient] 忽略未知包类型 pk_type {pkType}");
                    break;
            }
        }

        private async UniTask WriteFrameAsync(PkType pkType, IMessage msg, CancellationToken ct)
        {
            var stream = _stream;
            if (stream == null)
            {
                throw new IOException("Gate 未连接");
            }

            var bodyLen = msg.CalculateSize();
            var payloadLen = TypeFieldBytes + bodyLen;
            if (payloadLen > MaxPacketBytes)
            {
                throw new InvalidOperationException($"packet size {payloadLen} exceeds limit");
            }

            var totalLen = FrameHeadBytes + bodyLen;
            var frame = ArrayPool<byte>.Shared.Rent(totalLen);
            try
            {
                frame[0] = (byte)(payloadLen >> 24);
                frame[1] = (byte)(payloadLen >> 16);
                frame[2] = (byte)(payloadLen >> 8);
                frame[3] = (byte)payloadLen;
                frame[4] = (byte)pkType;

                if (bodyLen > 0)
                {
                    msg.WriteTo(new Span<byte>(frame, FrameHeadBytes, bodyLen));
                }

                await _writeLock.WaitAsync(ct);
                try
                {
                    await stream.WriteAsync(frame, 0, totalLen, ct);
                }
                finally
                {
                    _writeLock.Release();
                }
            }
            finally
            {
                ArrayPool<byte>.Shared.Return(frame);
            }
        }

        private void CloseInternal(string reason)
        {
            if (Interlocked.Exchange(ref _closeFlag, 1) != 0)
            {
                return;
            }

            try { _connCts?.Cancel(); } catch { }
            try { _stream?.Close(); } catch { }
            try { _tcp?.Close(); } catch { }

            _connCts?.Dispose();
            _connCts = null;
            _stream = null;
            _tcp = null;
            _pendingPings.Clear();

            var closedEx = new IOException($"Gate 连接已关闭 reason {reason}");
            foreach (var kv in _pendingReqs)
            {
                if (_pendingReqs.TryRemove(kv.Key, out var tcs))
                {
                    tcs.TrySetException(closedEx);
                }
            }

            if (!_manualClose && !_kicked)
            {
                NotifyDisconnectedAsync(reason).Forget();
            }
        }

        private async UniTaskVoid NotifyDisconnectedAsync(string reason)
        {
            await UniTask.SwitchToMainThread();
            Debug.LogWarning($"[GateClient] 连接断开 reason {reason}");
            OnDisconnected?.Invoke(reason);
        }

        private uint NextSeq()
        {
            return (uint)Interlocked.Increment(ref _seqCounter);
        }

        private static T ParseMessage<T>(MessageParser<T> parser, byte[] buf, int offset, int count) where T : IMessage<T>
        {
            using var input = new CodedInputStream(buf, offset, count);
            return parser.ParseFrom(input);
        }

        private static async UniTask<bool> ReadExactAsync(NetworkStream stream, byte[] buf, int offset, int count, CancellationToken ct)
        {
            var readTotal = 0;
            while (readTotal < count)
            {
                var n = await stream.ReadAsync(buf, offset + readTotal, count - readTotal, ct);
                if (n <= 0)
                {
                    return false;
                }
                readTotal += n;
            }
            return true;
        }
    }
}