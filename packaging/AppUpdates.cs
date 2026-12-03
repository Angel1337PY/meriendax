using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.IO.Compression;
using System.Net;
using System.Security.Cryptography;
using System.Text;
using System.Text.RegularExpressions;
using System.Web.Script.Serialization;

internal static class AppUpdates
{
    static readonly JavaScriptSerializer Json = new JavaScriptSerializer { MaxJsonLength = 1048576, RecursionLimit = 16 };
    static string Quote(string value) { return "\"" + value.Replace("\"", "\\\"") + "\""; }
    static string Hash(Stream stream) { using(var sha=SHA256.Create()) return BitConverter.ToString(sha.ComputeHash(stream)).Replace("-", "").ToLowerInvariant(); }
    static bool Allowed(string name) {
        return name=="index.php" || name=="photo.php" || name=="database.sql" || Regex.IsMatch(name,@"^app/(?:[A-Za-z0-9_-]+/)*[A-Za-z0-9_.-]+\.php$") || Regex.IsMatch(name,@"^reports/[A-Za-z0-9_.-]+\.jrxml$") || Regex.IsMatch(name,@"^assets/[A-Za-z0-9_.-]+\.(css|js)$");
    }
    static Dictionary<string,object> Object(string content) { return Json.Deserialize<Dictionary<string,object>>(content); }
    static void ValidatePhp(string path,string runtime) {
        var info=new ProcessStartInfo(Path.Combine(runtime,"php","php.exe"));
        info.Arguments="-n -d "+Quote("extension_dir="+Path.Combine(runtime,"php","ext"))+" -d extension=pdo_sqlite -l "+Quote(path);
        info.UseShellExecute=false;info.CreateNoWindow=true;info.RedirectStandardOutput=true;info.RedirectStandardError=true;
        using(var process=Process.Start(info)) { string output=process.StandardOutput.ReadToEnd()+process.StandardError.ReadToEnd();process.WaitForExit();if(process.ExitCode!=0)throw new InvalidDataException("PHP invalido: "+output); }
    }
    public static int Install(string package,bool rollback,string dataDir,string runtime) {
        string updates=Path.Combine(dataDir,"updates");Directory.CreateDirectory(updates);
        using(var updateLock=new FileStream(Path.Combine(updates,".install.lock"),FileMode.OpenOrCreate,FileAccess.ReadWrite,FileShare.None)) {
            string release=null;
            if(!rollback) {
                if(!File.Exists(package) || new FileInfo(package).Length>20971520)throw new InvalidDataException("Paquete inexistente o mayor de 20 MB.");
                using(var archive=ZipFile.OpenRead(package)) {
                    if(archive.Entries.Count>301)throw new InvalidDataException("Demasiados archivos en el paquete.");
                    var entry=archive.GetEntry("meriendax-update.json");
                    if(entry==null || entry.Length>1048576)throw new InvalidDataException("Falta el manifiesto de actualizacion.");
                    Dictionary<string,object> manifest;
                    using(var reader=new StreamReader(entry.Open()))manifest=Object(reader.ReadToEnd());
                    if(Convert.ToInt32(manifest["format"])!=1 || Convert.ToInt32(manifest["minimum_host_api"])>1)throw new InvalidDataException("La actualizacion requiere otro ejecutable servidor.");
                    release=manifest["release_id"] as string;
                    if(release==null || !Regex.IsMatch(release,"^[a-f0-9]{64}$"))throw new InvalidDataException("Identificador de version invalido.");
                    var files=manifest["files"] as Dictionary<string,object>;
                    if(files==null || files.Count==0 || archive.Entries.Count!=files.Count+1)throw new InvalidDataException("Contenido del paquete no coincide con el manifiesto.");
                    foreach(string required in new[]{"index.php","photo.php","database.sql","app/database.php","assets/app.js","assets/style.css"})if(!files.ContainsKey(required))throw new InvalidDataException("Falta "+required);
                    var names=new List<string>(files.Keys);names.Sort(StringComparer.Ordinal);
                    var canonical=new StringBuilder();var unique=new HashSet<string>(StringComparer.OrdinalIgnoreCase);
                    foreach(string name in names) {
                        string expected=files[name] as string;
                        if(!Allowed(name) || name.Contains("..") || name.Contains("\\") || !unique.Add(name) || expected==null || !Regex.IsMatch(expected,"^[a-f0-9]{64}$"))throw new InvalidDataException("Ruta o hash no permitido: "+name);
                        canonical.Append(name).Append('=').Append(expected).Append('\n');
                    }
                    using(var bytes=new MemoryStream(Encoding.UTF8.GetBytes(canonical.ToString())))if(Hash(bytes)!=release)throw new InvalidDataException("El manifiesto fue alterado.");
                    string stage=Path.Combine(updates,"staging-"+Guid.NewGuid().ToString("N"));Directory.CreateDirectory(stage);
                    long expanded=0;
                    foreach(string name in names) {
                        var item=archive.GetEntry(name);
                        if(item==null || item.Length>5242880 || ((item.ExternalAttributes>>16)&0xF000)==0xA000)throw new InvalidDataException("Archivo invalido: "+name);
                        string target=Path.GetFullPath(Path.Combine(stage,name));
                        if(!target.StartsWith(stage+Path.DirectorySeparatorChar,StringComparison.OrdinalIgnoreCase))throw new InvalidDataException("Ruta fuera del paquete.");
                        Directory.CreateDirectory(Path.GetDirectoryName(target));
                        using(var input=item.Open())using(var output=File.Create(target)) {
                            byte[] buffer=new byte[8192];int count;long size=0;
                            while((count=input.Read(buffer,0,buffer.Length))>0) { size+=count;expanded+=count;if(size>5242880 || expanded>20971520)throw new InvalidDataException("Contenido expandido demasiado grande.");output.Write(buffer,0,count); }
                        }
                        using(var input=File.OpenRead(target))if(Hash(input)!=(string)files[name])throw new InvalidDataException("Archivo alterado: "+name);
                        if(name.EndsWith(".php",StringComparison.OrdinalIgnoreCase))ValidatePhp(target,runtime);
                    }
                    File.WriteAllText(Path.Combine(stage,"meriendax-update.json"),Json.Serialize(manifest),new UTF8Encoding(false));
                    string releases=Path.Combine(updates,"releases");Directory.CreateDirectory(releases);string destination=Path.Combine(releases,release);
                    if(!Directory.Exists(destination))Directory.Move(stage,destination);
                    else foreach(string name in names)using(var input=File.OpenRead(Path.Combine(destination,name)))if(Hash(input)!=(string)files[name])throw new InvalidDataException("Version instalada modificada: "+name);
                }
            }
            string serverFile=Path.Combine(dataDir,".server.json");
            if(!File.Exists(serverFile))throw new InvalidOperationException("Inicia MeriendaX-Servidor antes de aplicar actualizaciones.");
            var server=Object(File.ReadAllText(serverFile));
            string key=File.ReadAllText(Path.Combine(dataDir,".update-key")).Trim();
            var request=(HttpWebRequest)WebRequest.Create((string)server["url"]+"__meriendax/update");
            request.Method="POST";request.ContentType="application/json";request.Headers["X-MeriendaX-Update-Key"]=key;request.Proxy=null;request.Timeout=120000;
            string body=Json.Serialize(rollback ? new Dictionary<string,object>{{"action","rollback"}} : new Dictionary<string,object>{{"action","activate"},{"release",release}});
            byte[] content=Encoding.UTF8.GetBytes(body);request.ContentLength=content.Length;
            using(var output=request.GetRequestStream())output.Write(content,0,content.Length);
            try { using(var response=request.GetResponse())using(var reader=new StreamReader(response.GetResponseStream()))Console.WriteLine(reader.ReadToEnd()); }
            catch(WebException ex) { if(ex.Response!=null)using(var reader=new StreamReader(ex.Response.GetResponseStream()))throw new InvalidOperationException(reader.ReadToEnd());throw; }
            Console.WriteLine(rollback ? "Version anterior activada. La base actual se conserva." : "Actualizacion aplicada sin reiniciar el servidor. Refresca la pagina.");return 0;
        }
    }
}
