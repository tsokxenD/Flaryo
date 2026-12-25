package app.emberlane.proxy;
import android.content.*;import android.database.*;import android.net.Uri;import android.os.*;import android.provider.OpenableColumns;import java.io.*;
/** Private, read-only, URI-granted access to an integrity-verified APK for Android's installer. */
public final class UpdateProvider extends ContentProvider{
 static final String MIME="application/vnd.android.package-archive";
 static File folder(Context c){return new File(c.getCacheDir(),"verified-updates");}
 static Uri uri(Context c,String hash){return Uri.parse("content://"+c.getPackageName()+".updates/"+hash+".apk");}
 private File file(Uri uri)throws FileNotFoundException{
  Context c=getContext();String name=uri.getLastPathSegment();
  if(c==null||!"content".equals(uri.getScheme())||!(c.getPackageName()+".updates").equals(uri.getAuthority())||uri.getPathSegments().size()!=1||uri.getQuery()!=null||uri.getFragment()!=null||name==null||!name.matches("[0-9a-f]{64}\\.apk"))throw new FileNotFoundException();
  File f=new File(folder(c),name);if(!f.isFile())throw new FileNotFoundException();return f;
 }
 @Override public boolean onCreate(){return true;}
 @Override public String getType(Uri uri){return MIME;}
 @Override public Cursor query(Uri uri,String[] columns,String selection,String[] args,String sort){
  try{File f=file(uri);String[] requested=columns==null?new String[]{OpenableColumns.DISPLAY_NAME,OpenableColumns.SIZE}:columns;
   MatrixCursor m=new MatrixCursor(requested);Object[] row=new Object[requested.length];for(int i=0;i<row.length;i++){if(OpenableColumns.SIZE.equals(requested[i]))row[i]=f.length();if(OpenableColumns.DISPLAY_NAME.equals(requested[i]))row[i]="Flaryo-update.apk";}
   m.addRow(row);return m;
  }catch(FileNotFoundException e){return null;}
 }
 @Override public ParcelFileDescriptor openFile(Uri uri,String mode)throws FileNotFoundException{if(!"r".equals(mode))throw new FileNotFoundException();return ParcelFileDescriptor.open(file(uri),ParcelFileDescriptor.MODE_READ_ONLY);}
 @Override public Uri insert(Uri uri,ContentValues v){throw new UnsupportedOperationException();}@Override public int delete(Uri uri,String s,String[] a){throw new UnsupportedOperationException();}@Override public int update(Uri uri,ContentValues v,String s,String[] a){throw new UnsupportedOperationException();}
}
