from reportlab.pdfgen.canvas import Canvas
from reportlab.lib.styles import ParagraphStyle
from reportlab.platypus import Paragraph
from reportlab.lib.colors import HexColor
from pathlib import Path
from html import escape
import re
from io import BytesIO


d=Path('docs')
txt=(d/'manual-hefesto.md').read_text()
pages=txt.split('\n## ')
intro=pages.pop(0).split('\n',1)[1]
out=BytesIO()
c=Canvas(out,pagesize=(595,842))
c.setTitle('Manual de uso do Hefesto')
def draw(x,y,text,size=10,color='#f6f7fa',font='Helvetica'):
 c.setFillColor(HexColor(color));c.setFont(font,size);c.drawString(x,y,text)
for i,page in enumerate(pages,1):
 title,body=page.split('\n',1)
 title=title[5:]
 c.bookmarkPage(str(i));c.addOutlineEntry(title,str(i))
 c.setFillColor(HexColor('#0a0c0f'));c.rect(0,0,595,842,fill=1,stroke=0)
 c.setStrokeColor(HexColor('#bb510d'));c.line(0,774,595,774)
 c.setFillColor(HexColor('#101318'));c.rect(0,775,595,67,fill=1,stroke=0)
 c.drawImage(str(Path(__file__).parent/'painel_web/hefesto.jpg'),38,778,width=60,height=60)
 draw(103,800,'HEFESTO',17,'#ff710c','Helvetica-Bold')
 draw(207,801,'AUDITORIA INTERNA    /    MANUAL DE USO',10,'#ffffff','Helvetica-Bold')
 draw(510,800,'%02d'%i,17,'#ffffff','Helvetica-Bold')
 if i==1:body=intro+'\n### '+title+'\n'+body;title='Manual de uso do Hefesto'
 draw(43,730,title,23,'#f6f7fa','Helvetica-Bold')
 draw(43,32,'GASIC|Hefesto    /    Uso interno                                      17 de dezembro de 2026',9)
 draw(501,32,f'{i}  /  {len(pages)}',9)
 c.setStrokeColor(HexColor('#363b47'));c.line(43,52,552,52)
 for scale in (1.08,1.03,1,.96,.93,.90,.87,.84,.80):
  y=715;items=[];code=False
  for line in body.splitlines():
   if line.startswith(chr(96)*3):code=not code;continue
   if not line:continue
   if code:
    y-=15*scale
    items.append((None,y,line))
    continue
   h=line.startswith('### ')
   if h:y-=7*scale
   s=escape(re.sub(r'\[([^]]+)\]\([^)]+\)',r'\1',line.replace('### ','')))
   s=re.sub(r'\*\*(.+?)\*\*',r'<b>\1</b>',s).replace(chr(96),'')
   b=s.startswith('- ')
   if b:s='• '+s[2:]
   style=ParagraphStyle('p',fontName='Helvetica-Bold' if h else 'Helvetica',fontSize=(13.7 if h else 10.7)*scale,leading=(17 if h else 14.5)*scale,textColor=HexColor('#ff710c' if h else '#f6f7fa'),leftIndent=10 if b else 0,firstLineIndent=-10 if b else 0)
   p=Paragraph(s,style);y-=p.wrap(508,800)[1];items.append((p,y,None));y-=6*scale
  if y>=60:break
 print(i,scale,round(y));assert y>=59
 for p,y,line in items:
  if p:p.drawOn(c,43,y)
  else:
   c.setFillColor(HexColor('#1c2029'));c.rect(43,y-4,509,15*scale+.2,fill=1,stroke=0)
   draw(51,y,line,min(9.6*scale,810/max(len(line),1)),'#ffab66','Courier')
 c.showPage()
c.save()
data=out.getvalue()
(d/'manual-hefesto.pdf').write_bytes(data)
