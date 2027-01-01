using DNF115CN.Pvf;
using System.Buffers.Binary;
using System.IO.Compression;

public sealed record NativeAliasEntry(string Path,int Name,int Folder,byte[] Payload);
public static class NativeAliasBatchWriter
{
    public static byte[] Append(byte[] source,IReadOnlyList<NativeAliasEntry> additions)
    {
        if(additions.Count==0||additions.Count>20000)throw new InvalidDataException("Invalid batch size");
        using var old=PvfArchive.TryOpen(source,PvfArchiveFormat.Paged115,out var parsed,out string why)&&parsed!=null?parsed:throw new InvalidDataException(why);
        var hdr=old.Header;var key=PvfLayout.KeysFor(PvfArchiveFormat.Paged115);
        int oldTable=checked(hdr.FileCount*24),oldHash=48+oldTable,oldNames=oldHash+hdr.HashSize,oldGroups=oldNames+hdr.NameSize,oldBody=oldGroups+hdr.GroupCount*8;
        if(oldBody+hdr.BodySize!=source.Length)throw new InvalidDataException("Unexpected archive trailer");
        byte[] oldIndex=source.AsSpan(oldHash,hdr.HashSize).ToArray();
        Pvf115HashStreamResearch.TransformInPlace(oldIndex);
        int termStart=checked(4+hdr.FileCount*8);
        int originalTerms=BinaryPrimitives.ReadInt32LittleEndian(oldIndex.AsSpan(termStart));
        if(originalTerms<0||termStart+4+originalTerms*4!=oldIndex.Length)throw new InvalidDataException("Unsupported original index");
        var known=new HashSet<int>();
        for(int i=0;i<originalTerms;i++) known.Add(BinaryPrimitives.ReadInt32LittleEndian(oldIndex.AsSpan(termStart+4+i*4)));
        if(known.Count!=originalTerms)throw new InvalidDataException("Original term table repeated offsets");
        var paths=new HashSet<string>(StringComparer.OrdinalIgnoreCase);
        foreach(var a in additions)
        {
            if(!paths.Add(a.Path)||old.FindIndex(a.Path)>=0||a.Payload.Length==0||a.Payload.Length>1_048_576)throw new InvalidDataException("Conflicting or oversized path "+a.Path);
            if(old.Strings.Resolve(a.Folder)+"/"+old.Strings.Resolve(a.Name)!=a.Path)throw new InvalidDataException("Wrong new path references");
            known.Add(a.Folder);known.Add(a.Name);
        }
        var groups=new List<(byte[] Bytes,int Plain)>();
        var rows=new List<PvfFileItem>(additions.Count);
        const int perChunk=96;
        for(int i=0;i<additions.Count;)
        {
            int chunk=hdr.GroupCount+groups.Count;
            using var raw=new MemoryStream();
            int limit=Math.Min(additions.Count,i+perChunk);
            for(;i<limit;i++)
            {
                var item=additions[i];
                rows.Add(new PvfFileItem(item.Name,item.Folder,chunk,checked((int)raw.Length),item.Payload.Length,1));
                raw.Write(item.Payload);
            }
            using var output=new MemoryStream();
            using(var z=new ZLibStream(output,CompressionLevel.Optimal,true))raw.WriteTo(z);
            byte[] compressed=output.ToArray();
            PvfCipher.Transform(key.BodyChunk,compressed,key.Scheme,PvfCipher.DataConstant);
            groups.Add((compressed,checked((int)raw.Length)));
        }
        int fileCount=checked(hdr.FileCount+rows.Count), groupCount=checked(hdr.GroupCount+groups.Count);
        int newHashLength=checked(8+fileCount*8+known.Count*4),newHashAt=checked(48+fileCount*24),newNamesAt=checked(newHashAt+newHashLength),newGroupsAt=checked(newNamesAt+hdr.NameSize),newBodyAt=checked(newGroupsAt+groupCount*8);
        int newBodySize=checked(hdr.BodySize+groups.Sum(g=>g.Bytes.Length));
        byte[] all=new byte[checked(newBodyAt+newBodySize)];
        source.AsSpan(48,oldTable).CopyTo(all.AsSpan(48));
        for(int i=0;i<rows.Count;i++)
        {
            var a=rows[i];var r=all.AsSpan(48+(hdr.FileCount+i)*24,24);
            BinaryPrimitives.WriteInt32LittleEndian(r,a.NameOffset);
            BinaryPrimitives.WriteInt32LittleEndian(r[4..],a.PathOffset);
            BinaryPrimitives.WriteInt32LittleEndian(r[8..],a.ChunkIndex);
            BinaryPrimitives.WriteInt32LittleEndian(r[12..],a.DataOffset);
            BinaryPrimitives.WriteInt32LittleEndian(r[16..],a.DataSize);
            BinaryPrimitives.WriteInt32LittleEndian(r[20..],a.DataType);
        }
        source.AsSpan(oldNames,hdr.NameSize).CopyTo(all.AsSpan(newNamesAt));
        byte[] oldGroupBytes=source.AsSpan(oldGroups,hdr.GroupCount*8).ToArray();
        PvfCipher.Transform(key.GroupTable,oldGroupBytes,key.Scheme,PvfCipher.DataConstant);
        byte[] newGroupBytes=new byte[groupCount*8];
        oldGroupBytes.CopyTo(newGroupBytes,0);
        source.AsSpan(oldBody,hdr.BodySize).CopyTo(all.AsSpan(newBodyAt));
        int bodyPos=hdr.BodySize;
        for(int i=0;i<groups.Count;i++)
        {
            var g=groups[i];g.Bytes.CopyTo(all,newBodyAt+bodyPos);bodyPos+=g.Bytes.Length;
            BinaryPrimitives.WriteInt32LittleEndian(newGroupBytes.AsSpan((hdr.GroupCount+i)*8,4),bodyPos);
            BinaryPrimitives.WriteInt32LittleEndian(newGroupBytes.AsSpan((hdr.GroupCount+i)*8+4,4),g.Plain);
        }
        PvfCipher.Transform(key.GroupTable,newGroupBytes,key.Scheme,PvfCipher.DataConstant);
        newGroupBytes.CopyTo(all,newGroupsAt);
        byte[] header=source.AsSpan(0,48).ToArray();PvfCipher.Transform(key.Header,header,key.Scheme,PvfCipher.DataConstant);
        BinaryPrimitives.WriteInt32LittleEndian(header.AsSpan(24,4),fileCount);
        BinaryPrimitives.WriteInt32LittleEndian(header.AsSpan(32,4),newBodySize);
        BinaryPrimitives.WriteInt32LittleEndian(header.AsSpan(36,4),groupCount);
        BinaryPrimitives.WriteInt32LittleEndian(header.AsSpan(40,4),newHashLength);
        PvfCipher.Transform(key.Header,header,key.Scheme,PvfCipher.DataConstant);header.CopyTo(all,0);
        using var temporary=PvfArchive.TryOpen(all,PvfArchiveFormat.Paged115,out var t,out string tw)&&t!=null?t:throw new InvalidDataException("Temporary archive invalid "+tw);
        byte[] rebuilt=Pvf115HashIndexBuilder.BuildCanonical(temporary);
        if(rebuilt.Length!=newHashLength)throw new InvalidDataException("Index length mismatch");
        Pvf115HashStreamResearch.TransformInPlace(rebuilt);
        oldIndex.AsSpan(4,hdr.FileCount*8).CopyTo(rebuilt.AsSpan(4,hdr.FileCount*8));
        Pvf115HashStreamResearch.TransformInPlace(rebuilt);rebuilt.CopyTo(all,newHashAt);
        Console.WriteLine($"Batch prepared {rows.Count} files in {groups.Count} compressed chunks, total added bytes={all.Length-source.Length}");
        using var verify=PvfArchive.TryOpen(all,PvfArchiveFormat.Paged115,out var v,out string vw)&&v!=null?v:throw new InvalidDataException("Final archive invalid "+vw);
        for(int i=0;i<additions.Count;i++)
        {
            int at=hdr.FileCount+i;var requested=additions[i];
            if(verify.GetPath(at)!=requested.Path||!verify.ReadRaw(at).AsSpan().SequenceEqual(requested.Payload))throw new InvalidDataException("New asset verification failed "+requested.Path);
        }
        return all;
    }
}
