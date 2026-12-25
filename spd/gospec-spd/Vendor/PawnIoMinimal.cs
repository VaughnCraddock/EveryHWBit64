// Minimal PawnIO user-mode wrapper for GoSpec's SPD sidecar.
//
// Implements exactly the surface RAMSPDToolkitDriver needs
// (LoadModuleFromResource / IsLoaded / ExecuteHr / Close) with plain
// P/Invoke, speaking the PawnIO device protocol:
//   device  \\?\GLOBALROOT\Device\PawnIO
//   IOCTL load-binary  (device type 41394, function 0x821)
//   IOCTL execute-fn   (device type 41394, function 0x841, 32-byte
//                       ASCII function name followed by int64 args)
// Protocol constants are facts from the PawnIO project (namazso/PawnIO,
// GPL-2.0); this file is original code written for GoSpec.
using System;
using System.IO;
using System.Reflection;
using System.Runtime.InteropServices;
using System.Text;
using Microsoft.Win32.SafeHandles;

namespace LibreHardwareMonitor.PawnIo
{
    public class PawnIo
    {
        private const uint DEVICE_TYPE = 41394u << 16;
        private const int FN_NAME_LENGTH = 32;
        private const uint IOCTL_PIO_EXECUTE_FN = 0x841 << 2;
        private const uint IOCTL_PIO_LOAD_BINARY = 0x821 << 2;
        private const uint CTL_LOAD = DEVICE_TYPE | IOCTL_PIO_LOAD_BINARY;
        private const uint CTL_EXEC = DEVICE_TYPE | IOCTL_PIO_EXECUTE_FN;

        private const uint GENERIC_READ = 0x80000000;
        private const uint GENERIC_WRITE = 0x40000000;
        private const uint FILE_SHARE_READ = 0x00000001;
        private const uint FILE_SHARE_WRITE = 0x00000002;
        private const uint OPEN_EXISTING = 3;
        private const uint FILE_ATTRIBUTE_NORMAL = 0x00000080;

        [DllImport("kernel32.dll", SetLastError = true, CharSet = CharSet.Unicode)]
        private static extern SafeFileHandle CreateFile(
            string lpFileName, uint dwDesiredAccess, uint dwShareMode,
            IntPtr lpSecurityAttributes, uint dwCreationDisposition,
            uint dwFlagsAndAttributes, IntPtr hTemplateFile);

        [DllImport("kernel32.dll", SetLastError = true)]
        private static extern bool DeviceIoControl(
            SafeFileHandle hDevice, uint dwIoControlCode,
            byte[] lpInBuffer, uint nInBufferSize,
            byte[] lpOutBuffer, uint nOutBufferSize,
            out uint lpBytesReturned, IntPtr lpOverlapped);

        private readonly SafeFileHandle _handle;

        private PawnIo(SafeFileHandle handle) => _handle = handle;

        public bool IsLoaded => _handle != null && !_handle.IsInvalid && !_handle.IsClosed;

        internal static PawnIo LoadModuleFromResource(Assembly assembly, string resourceName)
        {
            SafeFileHandle handle = CreateFile(
                @"\\?\GLOBALROOT\Device\PawnIO",
                GENERIC_READ | GENERIC_WRITE,
                FILE_SHARE_READ | FILE_SHARE_WRITE,
                IntPtr.Zero, OPEN_EXISTING, FILE_ATTRIBUTE_NORMAL, IntPtr.Zero);

            if (handle == null || handle.IsInvalid)
                return new PawnIo(null);

            using Stream stream = assembly.GetManifestResourceStream(resourceName);
            if (stream == null)
                return new PawnIo(null);
            using var memory = new MemoryStream();
            stream.CopyTo(memory);
            byte[] bin = memory.ToArray();

            if (DeviceIoControl(handle, CTL_LOAD, bin, (uint)bin.Length, null, 0, out _, IntPtr.Zero))
                return new PawnIo(handle);

            handle.Close();
            return new PawnIo(null);
        }

        public void Close()
        {
            if (IsLoaded)
                _handle.Close();
        }

        public int ExecuteHr(string name, long[] inBuffer, uint inSize, long[] outBuffer, uint outSize, out uint returnSize)
        {
            if (inBuffer.Length < inSize)
                throw new ArgumentOutOfRangeException(nameof(inSize));
            if (outBuffer.Length < outSize)
                throw new ArgumentOutOfRangeException(nameof(outSize));

            returnSize = 0;
            if (!IsLoaded)
                return 0;

            byte[] output = new byte[outSize * sizeof(long)];
            byte[] totalInput = new byte[(inSize * sizeof(long)) + FN_NAME_LENGTH];
            Buffer.BlockCopy(Encoding.ASCII.GetBytes(name), 0, totalInput, 0, Math.Min(FN_NAME_LENGTH - 1, name.Length));
            Buffer.BlockCopy(inBuffer, 0, totalInput, FN_NAME_LENGTH, (int)inSize * sizeof(long));

            if (DeviceIoControl(_handle, CTL_EXEC, totalInput, (uint)totalInput.Length, output, (uint)output.Length, out uint read, IntPtr.Zero))
            {
                Buffer.BlockCopy(output, 0, outBuffer, 0, Math.Min((int)read, outBuffer.Length * sizeof(long)));
                returnSize = read / sizeof(long);
                return 0;
            }

            int err = Marshal.GetLastWin32Error();
            return unchecked((int)(0x80070000u | (uint)(err & 0xFFFF)));
        }
    }
}
