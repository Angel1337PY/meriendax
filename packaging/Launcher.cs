using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.IO.Compression;
using System.Net;
using System.Net.NetworkInformation;
using System.Reflection;
using System.Runtime.InteropServices;
using System.Security.Cryptography;
using System.Threading;

internal static class Launcher
{
    [DllImport("kernel32.dll", CharSet = CharSet.Unicode)] static extern IntPtr CreateJobObject(IntPtr attributes, string name);
    [DllImport("kernel32.dll")] static extern bool SetInformationJobObject(IntPtr job, int info, IntPtr data, uint size);
    [DllImport("kernel32.dll")] static extern bool AssignProcessToJobObject(IntPtr job, IntPtr process);
    [DllImport("kernel32.dll")] static extern bool CloseHandle(IntPtr handle);
    [StructLayout(LayoutKind.Sequential)] struct BasicLimits { public long ProcessTime, JobTime; public uint Flags; public UIntPtr MinWorkingSet, MaxWorkingSet; public uint ActiveProcesses; public UIntPtr Affinity; public uint Priority, Scheduling; }
    [StructLayout(LayoutKind.Sequential)] struct IoCounters { public ulong ReadOps, WriteOps, OtherOps, ReadBytes, WriteBytes, OtherBytes; }
    [StructLayout(LayoutKind.Sequential)] struct ExtendedLimits { public BasicLimits Basic; public IoCounters Io; public UIntPtr ProcessMemory, JobMemory, PeakProcessMemory, PeakJobMemory; }
    static IntPtr job;
    static Process server;
    static string Quote(string value) { return "\"" + value.Replace("\"", "\\\"") + "\""; }

    static void PrintNetworkAccess(string host, int port)
    {
        bool localOnly = IPAddress.IsLoopback(IPAddress.Parse(host));
        if (localOnly)
        {
            Console.WriteLine("Acceso solo desde este equipo. Para compartir en la red, ejecutar:\nMeriendaX.exe --host 0.0.0.0 --port " + port);
            return;
        }
        var addresses = new List<KeyValuePair<string, string>>();
        if (host != "0.0.0.0") addresses.Add(new KeyValuePair<string, string>(host, "IP configurada"));
        else
        {
            try
            {
                var seen = new HashSet<string>();
                foreach (var adapter in NetworkInterface.GetAllNetworkInterfaces())
                {
                    if (adapter.OperationalStatus != OperationalStatus.Up || adapter.NetworkInterfaceType == NetworkInterfaceType.Loopback || adapter.NetworkInterfaceType == NetworkInterfaceType.Tunnel) continue;
                    foreach (var entry in adapter.GetIPProperties().UnicastAddresses)
                    {
                        var address = entry.Address;
                        if (address.AddressFamily != System.Net.Sockets.AddressFamily.InterNetwork || IPAddress.IsLoopback(address)) continue;
                        string ip = address.ToString();
                        if (ip == "0.0.0.0" || ip.StartsWith("169.254.") || !seen.Add(ip)) continue;
                        addresses.Add(new KeyValuePair<string, string>(ip, adapter.Name));
                    }
                }
            }
            catch (NetworkInformationException) { Console.WriteLine("No se pudieron consultar las IP locales. Consultarlas con ipconfig."); }
        }
        if (addresses.Count == 0) { Console.WriteLine("No se detecto una IPv4 de red activa. Revisa la conexion e inicia nuevamente."); return; }
        Console.WriteLine("\n=== MENSAJE PARA COMPARTIR EN LA MISMA RED ===");
        foreach (var address in addresses)
        {
            if (addresses.Count > 1) Console.WriteLine("Red: " + address.Value);
            Console.WriteLine("MeriendaX: hagan sus pedidos en http://" + address.Key + ":" + port + "/");
        }
        Console.WriteLine("============================================");
        if (addresses.Count > 1) Console.WriteLine("Hay varias IP. Comparte la correspondiente a la red del equipo.");
        Console.WriteLine("El firewall debe permitir el puerto " + port + " en la red privada.\n");
    }

    static string EnsureRuntime(string dataDir)
    {
                string runtime;
                using (var resource = Assembly.GetExecutingAssembly().GetManifestResourceStream("payload.zip"))
                {
                    string hash;
                    using (var sha = SHA256.Create()) hash = BitConverter.ToString(sha.ComputeHash(resource)).Replace("-", "").ToLowerInvariant();
                    resource.Position = 0;
                    runtime = Path.Combine(dataDir, "runtime", hash.Substring(0, 24));
                    if (!Directory.Exists(runtime))
                    {
                        Directory.CreateDirectory(Path.GetDirectoryName(runtime));
                        string temporary = runtime + "." + Guid.NewGuid().ToString("N").Substring(0, 12);
                        Directory.CreateDirectory(temporary);
                        using (var zip = new ZipArchive(resource, ZipArchiveMode.Read, true))
                        {
                            foreach (var entry in zip.Entries)
                            {
                                string target = Path.GetFullPath(Path.Combine(temporary, entry.FullName));
                                if (!target.StartsWith(temporary + Path.DirectorySeparatorChar, StringComparison.OrdinalIgnoreCase)) throw new InvalidDataException("Ruta invalida en el paquete.");
                                if (entry.Name.Length == 0) { Directory.CreateDirectory(target); continue; }
                                Directory.CreateDirectory(Path.GetDirectoryName(target));
                                entry.ExtractToFile(target);
                            }
                        }
                        File.WriteAllText(Path.Combine(temporary, ".runtime-hash"), hash);
                        // Antivirus y carpetas sincronizadas pueden retener los DLL unos instantes.
                        for (int attempt = 0; ; attempt++)
                        {
                            try { Directory.Move(temporary, runtime); break; }
                            catch (IOException) { if (attempt >= 9) throw; Thread.Sleep(200); }
                            catch (UnauthorizedAccessException) { if (attempt >= 9) throw; Thread.Sleep(200); }
                        }
                    }
                    if (File.ReadAllText(Path.Combine(runtime, ".runtime-hash")) != hash) throw new InvalidDataException("Runtime incorrecto.");
                }
        return runtime;
    }

    static int Main(string[] args)
    {
        string dataDir = Environment.GetEnvironmentVariable("MERIENDAX_DATA_DIR");
        if (String.IsNullOrEmpty(dataDir)) dataDir = Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData), "MeriendaX");
        string host = "127.0.0.1";
        int port = 8080;
        bool browser = true;
        string updatePackage = null; bool rollback = false;
        try
        {
            for (int i = 0; i < args.Length; i++)
            {
                if (args[i] == "--help") { Console.WriteLine("MeriendaX.exe [--host 127.0.0.1|0.0.0.0] [--port 8080] [--data-dir RUTA] [--no-browser] [--update paquete.zip | --rollback]\nCtrl+C para detener. Datos por defecto: %LOCALAPPDATA%\\MeriendaX"); return 0; }
                if (args[i] == "--rollback") { rollback = true; continue; }
                if (args[i] == "--no-browser") { browser = false; continue; }
                string option = args[i];
                if (++i >= args.Length) throw new ArgumentException("Falta el valor de " + option);
                if (option == "--update") updatePackage = Path.GetFullPath(args[i]);
                else if (option == "--host") host = args[i];
                else if (option == "--port") port = Int32.Parse(args[i]);
                else if (option == "--data-dir") dataDir = args[i];
                else throw new ArgumentException("Opcion desconocida: " + option);
            }
            IPAddress parsed;
            if (!IPAddress.TryParse(host, out parsed) || parsed.AddressFamily != System.Net.Sockets.AddressFamily.InterNetwork || port < 1 || port > 65535) throw new ArgumentException("Usar una direccion IPv4 y un puerto entre 1 y 65535.");
            dataDir = Path.GetFullPath(dataDir);
            Directory.CreateDirectory(dataDir);
            string runtime = EnsureRuntime(dataDir);
            if (updatePackage != null || rollback) return AppUpdates.Install(updatePackage, rollback, dataDir, runtime);
            using (var instanceLock = new FileStream(Path.Combine(dataDir, ".server.lock"), FileMode.OpenOrCreate, FileAccess.ReadWrite, FileShare.None))
            {
                string phpDir = Path.Combine(runtime, "php");
                string appDir = Path.Combine(runtime, "app");
                string url = "http://" + (host == "0.0.0.0" ? "127.0.0.1" : host) + ":" + port + "/";
                var info = new ProcessStartInfo(Path.Combine(phpDir, "php.exe"));
                info.Arguments = "-n -d " + Quote("extension_dir=" + Path.Combine(phpDir, "ext")) + " -d extension=pdo_sqlite -d upload_max_filesize=4M -d post_max_size=6M -d display_errors=0 -d log_errors=1 -d " + Quote("error_log=" + Path.Combine(dataDir, "php-error.log")) + " -S " + host + ":" + port + " -t " + Quote(appDir) + " " + Quote(Path.Combine(runtime, "host", "router.php"));
                info.WorkingDirectory = appDir;
                info.UseShellExecute = false;
                info.CreateNoWindow = true;
                info.RedirectStandardError = true;
                info.EnvironmentVariables["MERIENDAX_DATA_DIR"] = dataDir;
                info.EnvironmentVariables["MERIENDAX_BUNDLED_APP"] = appDir;
                info.EnvironmentVariables["MERIENDAX_PHP_EXT"] = Path.Combine(phpDir, "ext");
                info.EnvironmentVariables["MERIENDAX_HOST_API"] = "1";
                string keyFile = Path.Combine(dataDir, ".update-key");
                if (!File.Exists(keyFile)) {
                    byte[] secret = new byte[32]; using (var random = RandomNumberGenerator.Create()) random.GetBytes(secret);
                    File.WriteAllText(keyFile, BitConverter.ToString(secret).Replace("-", "").ToLowerInvariant());
                }
                job = CreateJobObject(IntPtr.Zero, null);
                if (job == IntPtr.Zero) throw new Exception("No se pudo crear el proceso supervisado.");
                var limits = new ExtendedLimits(); limits.Basic.Flags = 0x2000; // KILL_ON_JOB_CLOSE
                int size = Marshal.SizeOf(limits); IntPtr buffer = Marshal.AllocHGlobal(size);
                try { Marshal.StructureToPtr(limits, buffer, false); if (!SetInformationJobObject(job, 9, buffer, (uint)size)) throw new Exception("No se pudo configurar el proceso supervisado."); }
                finally { Marshal.FreeHGlobal(buffer); }
                server = new Process(); server.StartInfo = info;
                server.ErrorDataReceived += delegate(object sender, DataReceivedEventArgs ev) { if (ev.Data != null) Console.Error.WriteLine(ev.Data); };
                server.Start();
                if (!AssignProcessToJobObject(job, server.Handle)) throw new Exception("No se pudo supervisar PHP.");
                server.BeginErrorReadLine();
                Console.CancelKeyPress += delegate(object sender, ConsoleCancelEventArgs ev) { ev.Cancel = true; if (job != IntPtr.Zero) { CloseHandle(job); job = IntPtr.Zero; } };
                bool ready = false;
                for (int i = 0; i < 60 && !server.HasExited; i++)
                {
                    try { var request = (HttpWebRequest)WebRequest.Create(url); request.Timeout = 500; request.Proxy = null; using (var response = request.GetResponse()) { ready = true; } break; }
                    catch (WebException) { Thread.Sleep(100); }
                }
                if (server.HasExited || !ready) throw new Exception("No se pudo iniciar el servidor. Revisa el puerto y php-error.log.");
                Console.WriteLine("MeriendaX disponible en " + url + "\nDatos: " + dataDir + "\nCtrl+C para detener.");
                var serializer = new System.Web.Script.Serialization.JavaScriptSerializer();
                File.WriteAllText(Path.Combine(dataDir, ".server.json"), serializer.Serialize(new Dictionary<string, object> { { "url", url }, { "pid", server.Id }, { "host_api", 1 } }));
                PrintNetworkAccess(host, port);
                if (browser) Process.Start(new ProcessStartInfo(url) { UseShellExecute = true });
                server.WaitForExit();
                return server.ExitCode;
            }
        }
        catch (Exception ex) { Console.Error.WriteLine("MeriendaX: " + ex.Message); return 1; }
        finally
        {
            if (job != IntPtr.Zero) { CloseHandle(job); job = IntPtr.Zero; }
            if (server != null) { try { if (!server.HasExited) server.Kill(); } catch { } server.Dispose(); }
        }
    }
}
