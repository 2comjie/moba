using System;
using System.Numerics;
using System.Security.Cryptography;

namespace Moba.Net.Crypto
{
    public static class Ed25519
    {
        public const int SeedSize = 32;
        public const int PublicKeySize = 32;
        public const int SignatureSize = 64;

        private static readonly BigInteger P = (BigInteger.One << 255) - 19;
        private static readonly BigInteger L = (BigInteger.One << 252) + BigInteger.Parse("27742317777372353535851937790883648493");
        private static readonly BigInteger D = Mod(-121665 * ModInv(121666, P), P);
        private static readonly BigInteger TwoD = Mod(2 * D, P);

        private static readonly Point BasePoint = MakeBasePoint();

        private readonly struct Point
        {
            public readonly BigInteger X;
            public readonly BigInteger Y;
            public readonly BigInteger Z;
            public readonly BigInteger T;

            public Point(BigInteger x, BigInteger y, BigInteger z, BigInteger t)
            {
                X = x;
                Y = y;
                Z = z;
                T = t;
            }
        }

        private static Point MakeBasePoint()
        {
            var bx = BigInteger.Parse("15112221349535400772501151409588531511454012693041857206046113283949847762202");
            var by = BigInteger.Parse("46316835694926478169428394003475163141307993866256225615783033603165251855960");
            return new Point(bx, by, BigInteger.One, Mod(bx * by, P));
        }

        public static byte[] GenerateSeed()
        {
            var seed = new byte[SeedSize];
            using var rng = RandomNumberGenerator.Create();
            rng.GetBytes(seed);
            return seed;
        }

        public static byte[] PublicKeyFromSeed(byte[] seed)
        {
            if (seed == null || seed.Length != SeedSize)
            {
                throw new ArgumentException("Ed25519 seed must be 32 bytes", nameof(seed));
            }

            var h = Sha512(seed);
            var scalar = ClampScalar(h);
            return EncodePoint(ScalarMult(BasePoint, scalar));
        }

        public static byte[] Sign(byte[] seed, byte[] message)
        {
            if (seed == null || seed.Length != SeedSize)
            {
                throw new ArgumentException("Ed25519 seed must be 32 bytes", nameof(seed));
            }
            message ??= Array.Empty<byte>();

            var h = Sha512(seed);
            var a = ClampScalar(h);
            var pubKey = EncodePoint(ScalarMult(BasePoint, a));

            var rInput = new byte[32 + message.Length];
            Buffer.BlockCopy(h, 32, rInput, 0, 32);
            Buffer.BlockCopy(message, 0, rInput, 32, message.Length);
            var r = Mod(FromLittleEndianUnsigned(Sha512(rInput)), L);

            var rEncoded = EncodePoint(ScalarMult(BasePoint, r));

            var kInput = new byte[64 + message.Length];
            Buffer.BlockCopy(rEncoded, 0, kInput, 0, 32);
            Buffer.BlockCopy(pubKey, 0, kInput, 32, 32);
            Buffer.BlockCopy(message, 0, kInput, 64, message.Length);
            var k = Mod(FromLittleEndianUnsigned(Sha512(kInput)), L);

            var s = Mod(r + k * a, L);
            var sEncoded = ToLittleEndian32(s);

            var sig = new byte[SignatureSize];
            Buffer.BlockCopy(rEncoded, 0, sig, 0, 32);
            Buffer.BlockCopy(sEncoded, 0, sig, 32, 32);
            return sig;
        }

        public static string ToBase64Url(byte[] bytes)
        {
            return Convert.ToBase64String(bytes)
                .TrimEnd('=')
                .Replace('+', '-')
                .Replace('/', '_');
        }

        private static byte[] Sha512(byte[] data)
        {
            using var sha = SHA512.Create();
            return sha.ComputeHash(data);
        }

        private static BigInteger ClampScalar(byte[] h)
        {
            var clamped = new byte[32];
            Buffer.BlockCopy(h, 0, clamped, 0, 32);
            clamped[0] &= 248;
            clamped[31] &= 127;
            clamped[31] |= 64;
            return FromLittleEndianUnsigned(clamped);
        }

        private static Point Add(in Point p1, in Point p2)
        {
            var a = Mod((p1.Y - p1.X) * (p2.Y - p2.X), P);
            var b = Mod((p1.Y + p1.X) * (p2.Y + p2.X), P);
            var c = Mod(p1.T * TwoD * p2.T, P);
            var dd = Mod(p1.Z * 2 * p2.Z, P);
            var e = Mod(b - a, P);
            var f = Mod(dd - c, P);
            var g = Mod(dd + c, P);
            var h = Mod(b + a, P);
            return new Point(Mod(e * f, P), Mod(g * h, P), Mod(f * g, P), Mod(e * h, P));
        }

        private static Point ScalarMult(Point p, BigInteger scalar)
        {
            var acc = new Point(BigInteger.Zero, BigInteger.One, BigInteger.One, BigInteger.Zero);
            var cur = p;
            var k = scalar;
            while (k > BigInteger.Zero)
            {
                if (!k.IsEven)
                {
                    acc = Add(acc, cur);
                }
                cur = Add(cur, cur);
                k >>= 1;
            }
            return acc;
        }

        private static byte[] EncodePoint(in Point pt)
        {
            var zInv = ModInv(pt.Z, P);
            var x = Mod(pt.X * zInv, P);
            var y = Mod(pt.Y * zInv, P);
            var encoded = ToLittleEndian32(y);
            if (!x.IsEven)
            {
                encoded[31] |= 0x80;
            }
            return encoded;
        }

        private static BigInteger FromLittleEndianUnsigned(byte[] bytes)
        {
            var padded = new byte[bytes.Length + 1];
            Buffer.BlockCopy(bytes, 0, padded, 0, bytes.Length);
            return new BigInteger(padded);
        }

        private static byte[] ToLittleEndian32(BigInteger value)
        {
            var raw = value.ToByteArray();
            var output = new byte[32];
            var copyLen = Math.Min(raw.Length, 32);
            Buffer.BlockCopy(raw, 0, output, 0, copyLen);
            return output;
        }

        private static BigInteger Mod(BigInteger a, BigInteger m)
        {
            var r = a % m;
            return r.Sign < 0 ? r + m : r;
        }

        private static BigInteger ModInv(BigInteger a, BigInteger m)
        {
            return BigInteger.ModPow(Mod(a, m), m - 2, m);
        }
    }
}